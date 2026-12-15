package tts

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// SAPI 5 engine (Windows built-in + NaturalVoiceSAPIAdapter neural voices).
//
// SAPI speaks directly to the audio device — no mp3 synthesis, no network,
// near-zero latency. It requires a running SAPI token; the Natural
// neural voices (HsiaoChen, YunJhe, Xiaoxiao, …) are exposed by the
// NaturalVoiceSAPIAdapter add-on (https://github.com/gexgd0419/NaturalVoiceSAPIAdapter)
// once its 64-bit installer has been run.
//
// The COM environment is initialized lazily on the first SAPI call (once per
// process). mygo service methods already run on non-main goroutines, so
// CoInitializeEx(COINIT_APARTMENTTHREADED) is used per-goroutine; the SAPI
// object itself is guarded by a mutex so concurrent Speak/Stop calls are
// safe (the underlying SAPI token is single-threaded by design).

// sapiState is the process-wide SAPI state: the COM environment is
// initialized once, the SpVoice object is created lazily.
//
// IMPORTANT: every COM call (Speak/Stop/GetVoices/Release) must run on
// the SAME OS thread. Go goroutines migrate between threads, and SAPI's
// COM apartment binds to the first thread it sees — calling Stop() from a
// different thread either deadlocks the queue or silently no-ops. The
// dedicated OS thread below (a long-lived goroutine locked to one OS
// thread) receives all SAPI operations through a command channel; the
// caller blocks until the operation completes.
type sapiState struct {
	mu      sync.Mutex
	unknown *ole.IUnknown
	voice   *ole.IDispatch
	created bool
}

var (
	sapi         = &sapiState{}
	sapiCmdCh    = make(chan sapiCmd, 64)
	sapiThreadUp bool
)

type sapiCmd struct {
	fn   func()
	done chan error
}

// startSapiThread spins up the dedicated dispatcher goroutine (once).
func startSapiThread() {
	if sapiThreadUp {
		return
	}
	sapiThreadUp = true
	go func() {
		// Lock this goroutine to its OS thread for the app's lifetime;
		// COM calls made here always land on the same apartment.
		runtime.LockOSThread()
		if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
			log.Printf("[tts/sapi] 工作執行緒 COM 初始化: %v", err)
		} else {
			log.Printf("[tts/sapi] 专用 SAPI OS 执行緒已啟動（apartment 已鎖定）")
		}
		for cmd := range sapiCmdCh {
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("SAPI 工作執行緒 panic: %v", r)
					}
				}()
				cmd.fn()
			}()
			cmd.done <- err
		}
	}()
}

// onSapiThread runs f on the dedicated SAPI OS thread and waits for it,
// returning f's error.
func onSapiThread(f func()) error {
	startSapiThread()
	done := make(chan error, 1)
	sapiCmdCh <- sapiCmd{fn: f, done: done}
	return <-done
}

// initCOM bootstraps the COM environment for the calling goroutine.
// go-ole reports COM S_FALSE (0x80010106, "already initialized on this
// thread") as a non-nil error — that is the expected happy path after the
// first call, so we swallow it.
func initCOM() error {
	err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	if err != nil {
		if strings.Contains(err.Error(), "0x80010106") {
			return nil
		}
		return fmt.Errorf("COM 初始化失敗: %w", err)
	}
	return nil
}

// getSpVoice is kept for sapiListVoices / sapiSelectVoice which only
// enumerate voices (no speech). It reuses an existing object or creates
// one.
func getSpVoice() (*ole.IDispatch, error) {
	sapi.mu.Lock()
	defer sapi.mu.Unlock()
	if err := initCOM(); err != nil {
		return nil, err
	}
	if sapi.created && sapi.voice != nil {
		return sapi.voice, nil
	}
	unknown, err := oleutil.CreateObject("SAPI.SpVoice")
	if err != nil {
		return nil, fmt.Errorf("建立 SAPI.SpVoice 失敗（請確認 Windows SAPI 5 已安裝）: %w", err)
	}
	voice, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		unknown.Release()
		return nil, fmt.Errorf("取得 SAPI IDispatch 失敗: %w", err)
	}
	sapi.unknown = unknown
	sapi.voice = voice
	sapi.created = true
	log.Printf("[tts/sapi] SAPI.SpVoice 初始化完成")
	return voice, nil
}

// sapiListVoices enumerates every SAPI voice token and returns the
// descriptions (e.g. "Microsoft HsiaoChen - 中文(台灣)", "Natural: …").
func sapiListVoices() ([]string, error) {
	voice, err := getSpVoice()
	if err != nil {
		return nil, err
	}
	res, err := oleutil.CallMethod(voice, "GetVoices")
	if err != nil {
		return nil, fmt.Errorf("SAPI GetVoices 失敗: %w", err)
	}
	voices := res.ToIDispatch()
	if voices == nil {
		return nil, fmt.Errorf("SAPI 語音清單為 null")
	}
	defer voices.Release()
	countRes, _ := oleutil.GetProperty(voices, "Count")
	count := int(countRes.Val)
	names := make([]string, 0, count)
	for i := 0; i < count; i++ {
		itemRes, _ := oleutil.CallMethod(voices, "Item", i)
		item := itemRes.ToIDispatch()
		if item == nil {
			continue
		}
		descRes, _ := oleutil.CallMethod(item, "GetDescription")
		names = append(names, descRes.ToString())
		item.Release()
	}
	return names, nil
}

// sapiSelectVoice picks the best voice matching `name` (a substring of a
// SAPI description such as "Yunyang" or "HsiaoChen") and assigns it to
// SpVoice via PutPropertyRef (critical: PutProperty silently falls back to
// the default mechanical voice when assigning a COM reference).
// name = "" or "auto" uses the preferred Online (Natural) neural voice
// ("Microsoft Yunyang Online (Natural)"), falling back to the system
// default voice when none is available.
func sapiSelectVoice(voice *ole.IDispatch, name string) error {
	if name == "" || name == "auto" {
		name = "Yunyang Online (Natural)"
	}
	res, err := oleutil.CallMethod(voice, "GetVoices")
	if err != nil {
		return fmt.Errorf("SAPI GetVoices 失敗: %w", err)
	}
	voices := res.ToIDispatch()
	if voices == nil {
		return fmt.Errorf("SAPI 語音清單為 null")
	}
	defer voices.Release()
	countRes, _ := oleutil.GetProperty(voices, "Count")
	count := int(countRes.Val)
	needle := strings.ToLower(name)
	// First pass: exact / "Online (Natural)" neural match preferred.
	for i := 0; i < count; i++ {
		itemRes, _ := oleutil.CallMethod(voices, "Item", i)
		item := itemRes.ToIDispatch()
		if item == nil {
			continue
		}
		descRes, _ := oleutil.CallMethod(item, "GetDescription")
		desc := descRes.ToString()
		if strings.Contains(strings.ToLower(desc), needle) &&
			(strings.Contains(strings.ToLower(desc), "natural") || strings.Contains(strings.ToLower(desc), "online")) {
			if _, err := oleutil.PutPropertyRef(voice, "Voice", item); err != nil {
				item.Release()
				return fmt.Errorf("切換語音「%s」失敗: %w", name, err)
			}
			item.Release()
			log.Printf("[tts/sapi] 已選用語音: %s", desc)
			return nil
		}
		item.Release()
	}
	// Second pass: any description containing the needle (built-in token).
	for i := 0; i < count; i++ {
		itemRes, _ := oleutil.CallMethod(voices, "Item", i)
		item := itemRes.ToIDispatch()
		if item == nil {
			continue
		}
		descRes, _ := oleutil.CallMethod(item, "GetDescription")
		desc := descRes.ToString()
		if strings.Contains(strings.ToLower(desc), needle) &&
			!strings.Contains(strings.ToLower(desc), "natural") &&
			!strings.Contains(strings.ToLower(desc), "online") {
			// Never silently fall back to a mechanical token when a
			// neural voice was requested — report the miss instead so
			// the caller (and the settings UI) knows the adapter is
			// not responding right now.
			item.Release()
			continue
		}
		item.Release()
	}
	log.Printf("[tts/sapi] 找不到「%s」的 Online/Natural 語音，可能 adapter 未就緒", name)
	return fmt.Errorf("找不到「%s」的 Online (Natural) 語音（NaturalVoiceSAPIAdapter 可能尚未就緒，請稍後再試或在設定頁按「重新偵測」）", name)
}

// sapiSetRate maps the UI speed factor (0.5–2.0) onto SAPI's Rate range
// (-10..+10): 1.0 → 0, 2.0 → +10, 0.5 → -5.
func sapiSetRate(voice *ole.IDispatch, speed string) {
	rate := parseSpeed(speed)
	r := int((rate - 1.0) * 10.0)
	if r > 10 {
		r = 10
	}
	if r < -10 {
		r = -10
	}
	_, _ = oleutil.PutProperty(voice, "Rate", r)
	_, _ = oleutil.PutProperty(voice, "Volume", 100)
}

// SapiSpeak starts speaking `text` with the SAPI engine and returns
// immediately (SpeakAsync). voiceName is a SAPI description substring such
// as "HsiaoChen" / "Natural"; "" or "auto" uses the system default voice.
// speed is the UI speed factor string ("" uses the default 1.15).
//
// Long text is fed to SAPI in sentence-sized pieces (max ~200 chars)
// instead of one giant utterance: the "Online (Natural)" token streams from
// the network, and SpVoice.Stop() cannot flush its internal pending buffer
// when the whole article was queued at once — the tail keeps playing.
// With small chunks Stop() is reliable: at most the in-flight sentence
// (~5 s) plays out, then silence.
func SapiSpeak(text, voiceName, speed string) error {
	// All SAPI COM calls run on the dedicated OS thread (SAPI's COM
	// apartment binds to a single thread; cross-thread calls deadlock).
	var err error
	onSapiThread(func() {
		// A brand-new SpVoice per call: the previous one was released by
		// SapiStop (or never created). This guarantees a clean queue and a
		// fresh Online streaming pipeline.
		voice, e := freshSpVoiceOnThread()
		if e != nil {
			err = e
			return
		}
		if e := sapiSelectVoice(voice, voiceName); e != nil {
			err = e
			return
		}
		sapiSetRate(voice, speed)
		pieces := sapiSplitSentences(text, 200)
		// Queue pieces in order; SpeakAsync chains them.
		for _, p := range pieces {
			if _, e := oleutil.CallMethod(voice, "Speak", p, 1); e != nil {
				err = fmt.Errorf("SAPI Speak 失敗: %w", e)
				return
			}
		}
		log.Printf("[tts/sapi] SapiSpeak %d 字 / %d 段（語音=%s）", len(text), len(pieces), voiceName)
	})
	return err
}

// freshSpVoiceOnThread is the on-thread variant of freshSpVoice (must be
// called from inside onSapiThread).
func freshSpVoiceOnThread() (*ole.IDispatch, error) {
	sapi.mu.Lock()
	defer sapi.mu.Unlock()
	if e := initCOM(); e != nil {
		return nil, e
	}
	if sapi.voice != nil {
		sapi.voice.Release()
		sapi.voice = nil
	}
	if sapi.unknown != nil {
		sapi.unknown.Release()
		sapi.unknown = nil
	}
	sapi.created = false
	unknown, err := oleutil.CreateObject("SAPI.SpVoice")
	if err != nil {
		return nil, fmt.Errorf("建立 SAPI.SpVoice 失敗（請確認 Windows SAPI 5 已安裝）: %w", err)
	}
	voice, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		unknown.Release()
		return nil, fmt.Errorf("取得 SAPI IDispatch 失敗: %w", err)
	}
	sapi.unknown = unknown
	sapi.voice = voice
	sapi.created = true
	return voice, nil
}

// SapiState returns the SpVoice State property as an int:
// saplReady=0, saplSpeaking=1, saplPaused=2, saplStopped=3.
// The frontend polls this ~1x/sec; a "Ready" reading means the queue is
// drained (the natural "finished" signal — no duration guessing).
func SapiState() (int, error) {
	sapi.mu.Lock()
	voice := sapi.voice
	created := sapi.created
	sapi.mu.Unlock()
	if !created || voice == nil {
		// No active voice: report "stopped" so a poll after SapiStop
		// can never look like "still speaking".
		return 3, nil
	}
	res, err := oleutil.GetProperty(voice, "State")
	if err != nil {
		// Object released mid-read — treat as stopped.
		return 3, nil
	}
	// VARIANT.Val is int64 (holds the I4 directly).
	return int(res.Val), nil
}

// freshSpVoice is the off-thread entry point: dispatches to the dedicated
// SAPI OS thread and waits.
func freshSpVoice() (*ole.IDispatch, error) {
	var voice *ole.IDispatch
	var err error
	onSapiThread(func() {
		voice, err = freshSpVoiceOnThread()
	})
	if err != nil {
		return nil, err
	}
	return voice, nil
}

// sapiSplitSentences breaks text into pieces of at most `max` chars,
// cutting at punctuation when possible so each piece is a complete
// sentence (SAPI speaks a queued empty piece as instant silence, so the
// boundaries stay clean).
func sapiSplitSentences(text string, max int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if len(text) <= max {
		return []string{text}
	}
	var out []string
	rest := text
	for len(rest) > max {
		cut := -1
		win := rest[:max]
		for i := len(win) - 1; i >= 0; i-- {
			if strings.ContainsRune("。！？.!?；;", rune(win[i])) {
				cut = i + 1
				break
			}
		}
		if cut < max/2 {
			cut = max
		}
		out = append(out, strings.TrimSpace(rest[:cut]))
		rest = strings.TrimSpace(rest[cut:])
	}
	if rest != "" {
		out = append(out, rest)
	}
	var pieces []string
	for _, p := range out {
		if p != "" {
			pieces = append(pieces, p)
		}
	}
	return pieces
}

// releaseSpVoice tears down the current SpVoice COM object. This is the
// only reliable way to stop the "Online (Natural)" voice: Stop()/flush
// only aborts the current audio buffer, while the token's network stream
// keeps feeding new audio. Releasing the object tears down the whole
// pipeline; the next SapiSpeak rebuilds a fresh SpVoice.
func releaseSpVoice() {
	sapi.mu.Lock()
	defer sapi.mu.Unlock()
	if sapi.voice != nil {
		sapi.voice.Release()
		sapi.voice = nil
	}
	if sapi.unknown != nil {
		sapi.unknown.Release()
		sapi.unknown = nil
	}
	sapi.created = false
	log.Printf("[tts/sapi] SpVoice 已釋放（Online 串流管線已砍斷）")
}

// SapiStop cancels any in-progress SAPI speech: Stop + flush, then release
// the COM object so the Online streaming pipeline is fully torn down.
// Runs on the dedicated SAPI OS thread; the release is what actually stops
// the "Online (Natural)" network stream (Stop() alone cannot drain it).
func SapiStop() error {
	return onSapiThread(func() {
		if !sapi.created {
			return
		}
		sapi.mu.Lock()
		voice := sapi.voice
		sapi.mu.Unlock()
		if voice == nil {
			return
		}
		// One pass is enough when we release the object right after: the
		// release tears down the Online streaming pipeline that a plain
		// Stop() cannot reach.
		_, _ = oleutil.CallMethod(voice, "Stop")
		_, _ = oleutil.CallMethod(voice, "Speak", "", 1)
		releaseSpVoice()
		log.Printf("[tts/sapi] SapiStop 完成（COM 物件已釋放）")
	})
}

// SapiVoiceInfo is a curated neural-voice entry shown in the settings UI.
// Only the 8 voices listed in `sapiCurated` are ever returned; all other
// SAPI tokens (built-in mechanical, third-party) are hidden.
type SapiVoiceInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Found bool   `json:"found"`
}

// sapiCurated lists the neural voices the app offers, one male and one
// female per language. The needle must appear in the SAPI description
// (case-insensitive); "Online" or "Natural" must also be present so we
// never pick a mechanical token of the same name.
var sapiCurated = []struct {
	ID     string
	Label  string
	Needle string // matched against the SAPI description
}{
	{ID: "sapi.zh-Hans.m", Label: "簡中·雲揚（男）", Needle: "yunyang"},
	{ID: "sapi.zh-Hans.f", Label: "簡中·曉曉（女）", Needle: "xiaoxiao"},
	{ID: "sapi.zh-Hant.m", Label: "繁中·雲嘉（男）", Needle: "yunjhe"},
	{ID: "sapi.zh-Hant.f", Label: "繁中·曉鈴（女）", Needle: "hsiaoyu"},
	{ID: "sapi.en.m", Label: "英文·Guy（男）", Needle: "guy"},
	{ID: "sapi.en.f", Label: "英文·Jenny（女）", Needle: "jenny"},
	{ID: "sapi.ja.m", Label: "日語·大智（男）", Needle: "daichi"},
	{ID: "sapi.ja.f", Label: "日語·陽葵（女）", Needle: "shoko"},
}

// SapiVoices returns the curated neural-voice list with a Found flag set
// when a matching SAPI token exists on this machine (requires the
// "Online (Natural)" voice pack or NaturalVoiceSAPIAdapter).
func SapiVoices() []SapiVoiceInfo {
	all, err := sapiListVoices()
	if err != nil {
		log.Printf("[tts/sapi] 列出語音失敗: %v", err)
	}
	hay := make([]string, len(all))
	for i, d := range all {
		hay[i] = strings.ToLower(d)
	}
	out := make([]SapiVoiceInfo, 0, len(sapiCurated))
	for _, c := range sapiCurated {
		found := false
		for _, h := range hay {
			if strings.Contains(h, c.Needle) &&
				(strings.Contains(h, "online") || strings.Contains(h, "natural")) {
				found = true
				break
			}
		}
		out = append(out, SapiVoiceInfo{ID: c.ID, Label: c.Label, Found: found})
	}
	return out
}

// SapiVoiceNeedle returns the SAPI description substring for a curated
// voice ID ("" when unknown), used by SapiSpeak to force that token.
func SapiVoiceNeedle(id string) string {
	for _, c := range sapiCurated {
		if c.ID == id {
			return c.Needle
		}
	}
	return ""
}

// SapiHasYunyang reports whether the preferred "Yunyang Online (Natural)"
// voice token is available on this machine.
func SapiHasYunyang() bool {
	all, err := sapiListVoices()
	if err != nil {
		return false
	}
	for _, d := range all {
		dl := strings.ToLower(d)
		if strings.Contains(dl, "yunyang") &&
			(strings.Contains(dl, "online") || strings.Contains(dl, "natural")) {
			return true
		}
	}
	return false
}
