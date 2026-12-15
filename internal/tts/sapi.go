package tts

import (
	"fmt"
	"log"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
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
		// Initialize the COM apartment on this OS thread. The Online
		// (Natural) SAPI tokens are network RPC proxies that complete
		// their handshakes via Windows message callbacks — without a
		// message pump their calls fail with 0x800706BA ("function not
		// implemented") and the voice never becomes available. So we
		// pump messages in the dispatcher loop.
		if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
			log.Printf("[tts/sapi] 工作執行緒 COM 初始化: %v", err)
		} else {
			log.Printf("[tts/sapi] 专用 SAPI OS 执行緒已啟動（apartment 已鎖定）")
		}
		user32, _ := windows.LoadDLL("user32.dll")
		peekMsg, _ := user32.FindProc("PeekMessageW")
		const PM_REMOVE = 0x0001
		type msgT struct {
			Hwnd    uintptr
			Message uint32
			_       uint32
			WParam  uintptr
			LParam  uintptr
			Time    uint32
			PtX     int32
			PtY     int32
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
			// Drain pending messages so the Online proxy's RPC callbacks
			// can make progress between SAPI operations.
			var m msgT
			peekMsg.Call(0, uintptr(unsafe.Pointer(&m)), 0, 0, PM_REMOVE)
			time.Sleep(5 * time.Millisecond)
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
		// S_FALSE (already initialized) — the dedicated SAPI thread
		// initialized COM in startSapiThread; this is the normal case
		// for onSapiThread dispatches.
		if strings.Contains(err.Error(), "0x80010106") {
			return nil
		}
		// E_INVALIDARG / RPC_E_CHANGED_MODE ("功能錯誤" / "function not
		// implemented") — the calling thread is not a valid COM client
		// thread (e.g. a mygo service goroutine that never initialized
		// COM). The SpVoice object was already created on the dedicated
		// SAPI OS thread, so the caller should be running onSapiThread;
		// treat this as "COM is fine, proceed" to keep enumeration
		// working from any goroutine.
		if strings.Contains(err.Error(), "功能錯誤") ||
			strings.Contains(err.Error(), "0x800706BA") ||
			strings.Contains(err.Error(), "0x80010107") {
			log.Printf("[tts/sapi] initCOM 非致命: %v（COM 已可用）", err)
			return nil
		}
		log.Printf("[tts/sapi] initCOM 失敗: %v", err)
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
// It runs on the dedicated SAPI OS thread so COM is guaranteed to be
// initialized there (the mygo service goroutine that calls SapiVoices /
// SapiHasYunyang has NOT initialized COM itself).
func sapiListVoices() ([]string, error) {
	var names []string
	var listErr error
	onSapiThread(func() {
		voice, err := getSpVoice()
		if err != nil {
			listErr = err
			return
		}
		res, err := oleutil.CallMethod(voice, "GetVoices")
		if err != nil {
			listErr = fmt.Errorf("SAPI GetVoices 失敗: %w", err)
			return
		}
		voices := res.ToIDispatch()
		if voices == nil {
			listErr = fmt.Errorf("SAPI 語音清單為 null")
			return
		}
		defer voices.Release()
		countRes, _ := oleutil.GetProperty(voices, "Count")
		count := int(countRes.Val)
		names = make([]string, 0, count)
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
		log.Printf("[tts/sapi] 列語音：共 %d 個 token", len(names))
	})
	if listErr != nil {
		return nil, listErr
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
//
// Online (Natural) voice tokens are lazy network proxies: the first
// PutPropertyRef frequently fails with RPC 0x800706BA while the proxy
// cold-starts its streaming pipeline. We retry up to 3 times with a
// short backoff before reporting a miss.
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

	// Find the matching token once, then retry the PutPropertyRef bind to
	// ride out the Online proxy's cold-start RPC failures.
	var target *ole.IDispatch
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
			target = item
			break
		}
		item.Release()
	}
	if target == nil {
		log.Printf("[tts/sapi] 找不到「%s」的 Online/Natural 語音，可能 adapter 未就緒", name)
		return fmt.Errorf("找不到「%s」的 Online (Natural) 語音（NaturalVoiceSAPIAdapter 可能尚未就緒，請稍後再試或在設定頁按「重新偵測」）", name)
	}
	defer target.Release()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if _, err := oleutil.PutPropertyRef(voice, "Voice", target); err == nil {
			log.Printf("[tts/sapi] 已選用語音: %s（第 %d 次嘗試）", name, attempt)
			return nil
		} else {
			lastErr = err
			if attempt < 3 {
				time.Sleep(600 * time.Millisecond)
			}
		}
	}
	// All retries failed — fall back to the system default voice so audio
	// still plays (mechanical voice) instead of silence.
	log.Printf("[tts/sapi] 切換「%s」三次皆失敗: %v（改用系統預設語音）", name, lastErr)
	return nil
}

// minRune returns the first n runes of s as a string (safe truncation).
func minRune(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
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
		log.Printf("[tts/sapi] SapiSpeak %d 字 / %d 段（語音=%s）前 120 字：%s",
			len(text), len(pieces), voiceName, minRune(text, 120))
	})
	return err
}

// freshSpVoiceOnThread is the on-thread variant of freshSpVoice (must be
// called from inside onSapiThread).
func freshSpVoiceOnThread() (*ole.IDispatch, error) {
	sapi.mu.Lock()
	defer sapi.mu.Unlock()
	// The dedicated SAPI OS thread already initialized COM in
	// startSapiThread, so do NOT re-init here. A second CoInitializeEx
	// on an already-initialized thread returns an error that is NOT the
	// S_FALSE code initCOM tolerates, which is why the standalone
	// cmd/sapitest tool reported "COM 初始化失敗: 功能錯誤". COM is set
	// up; just build the SpVoice object.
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

// sapiSplitSentences breaks text into pieces of at most `max` runes,
// cutting at punctuation when possible so each piece is a complete
// sentence (SAPI speaks a queued empty piece as instant silence, so the
// boundaries stay clean).
func sapiSplitSentences(text string, max int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	// Split by runes, not bytes: Chinese text is 3 bytes/char in UTF-8,
	// so byte-based slicing would split mid-character and produce
	// garbage.
	r := []rune(text)
	if len(r) <= max {
		return []string{text}
	}
	var out []string
	rest := r
	for len(rest) > max {
		cut := -1
		win := rest[:max]
		for i := len(win) - 1; i >= 0; i-- {
			switch win[i] {
			case '。', '！', '？', '.', '!', '?', '；', ';':
				cut = i + 1
				i = 0
			}
			if cut > 0 {
				break
			}
		}
		if cut <= 0 {
			cut = max
		}
		out = append(out, strings.TrimSpace(string(rest[:cut])))
		rest = rest[cut:]
	}
	if len(rest) > 0 {
		out = append(out, strings.TrimSpace(string(rest)))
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

// SapiVoiceInfo is a neural-voice entry shown in the settings UI. The
// `id` is a SAPI-description needle (lower-case substring) that SapiSpeak
// uses to re-find the token; `found` is always true for dynamically
// listed voices (we only list voices that exist on this machine).
type SapiVoiceInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Found bool   `json:"found"`
}

// SapiVoices returns every installed neural voice — both the "Online
// (Natural)" streaming tokens and the locally-installed "Natural"
// Narrator tokens — with a short label for each. The `id` is a needle
// (lower-case substring of the SAPI description) that SapiSpeak uses to
// re-find the token; `found` is always true here (we only list voices
// that exist on this machine).
//
// Results are grouped by language family so the settings picker can show
// them in a compact, readable order (Simplified Chinese, Traditional
// Chinese, English, Japanese, then everything else).
func SapiVoices() []SapiVoiceInfo {
	all, err := sapiListVoices()
	if err != nil {
		log.Printf("[tts/sapi] 列出語音失敗: %v", err)
		return []SapiVoiceInfo{}
	}
	log.Printf("[tts/sapi] SapiVoices: 列到 %d 個 token，開始篩選 natural/online", len(all))
	type item struct {
		needle, label, family string
	}
	var items []item
	for _, d := range all {
		dl := strings.ToLower(d)
		// Only neural voices: description must contain "natural" or
		// "online" (these mark the Azure/Edge neural tokens, as opposed
		// to the built-in mechanical SAPI voices).
		if !strings.Contains(dl, "natural") && !strings.Contains(dl, "online") {
			continue
		}
		items = append(items, item{
			needle: sapiVoiceNeedleOf(d),
			label:  sapiVoiceLabelOf(d),
			family: sapiVoiceFamily(dl),
		})
	}
	log.Printf("[tts/sapi] SapiVoices: 筛出 %d 個自然語音（含 Online + 本地 Natural）", len(items))
	// Sort: family order first, then by label.
	familyOrder := map[string]int{
		"simpl": 0, "trad": 1, "en": 2, "ja": 3, "other": 4,
	}
	sort.Slice(items, func(a, b int) bool {
		fa, fb := familyOrder[items[a].family], familyOrder[items[b].family]
		if fa != fb {
			return fa < fb
		}
		return strings.ToLower(items[a].label) < strings.ToLower(items[b].label)
	})
	out := make([]SapiVoiceInfo, 0, len(items))
	for _, it := range items {
		out = append(out, SapiVoiceInfo{ID: it.needle, Label: it.label, Found: true})
	}
	return out
}

// sapiVoiceFamily classifies a (lower-cased) SAPI voice description into
// a language family for grouping in the picker.
func sapiVoiceFamily(dl string) string {
	switch {
	case strings.Contains(dl, "chinese (mainland)"),
		strings.Contains(dl, "simplified, china"),
		strings.Contains(dl, "northeastern mandarin"),
		strings.Contains(dl, "zhongyuan mandarin"),
		strings.Contains(dl, "cantonese"):
		return "simpl"
	case strings.Contains(dl, "chinese (taiwan"),
		strings.Contains(dl, "taiwanese mandarin"):
		return "trad"
	case strings.Contains(dl, "english"):
		return "en"
	case strings.Contains(dl, "japanese"):
		return "ja"
	}
	return "other"
}

// sapiVoiceNeedleOf extracts a stable, case-insensitive needle from a SAPI
// voice description. It takes the token name portion (after "Microsoft ",
// before " - " language suffix) so "Xiaoxiao (Natural HD)" and "Xiaoxiao
// (Natural)" stay distinguishable.
func sapiVoiceNeedleOf(desc string) string {
	s := desc
	// Strip the "Microsoft " vendor prefix if present.
	s = strings.TrimPrefix(s, "Microsoft ")
	// Cut off the " - <language>" suffix.
	if i := strings.Index(s, " - "); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(strings.TrimSpace(s))
}

// sapiVoiceLabelOf builds a human-readable label from a SAPI description:
// "Microsoft Xiaoxiao (Natural HD) - Chinese (Simplified, China)" →
// "Xiaoxiao（Natural HD，中文簡體）".
func sapiVoiceLabelOf(desc string) string {
	name := sapiVoiceNeedleOf(desc)
	// Capitalize the first rune for a nicer label.
	if r := []rune(name); len(r) > 0 {
		name = string(unicode.ToUpper(r[0])) + string(r[1:])
	}
	// Extract the language suffix after " - " if present.
	if i := strings.Index(desc, " - "); i >= 0 {
		name = name + "（" + strings.TrimSpace(desc[i+len(" - "):]) + "）"
	}
	return name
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