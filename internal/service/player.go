package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"ytgo/internal/config"
	"ytgo/internal/mpv"
	"ytgo/internal/storage"
	"ytgo/internal/translate"
	"ytgo/internal/yt"
	"ytgo/internal/xproc"
)

type PlaybackMode int

const (
	PlaybackInternal PlaybackMode = iota
	PlaybackExternalMPV
	PlaybackNative
)

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
const youtubeReferer = "https://www.youtube.com"

// sameLanguage reports whether two language codes refer to the same language
// for dual-subtitle purposes. Chinese variants (zh-Hans, zh-Hant, zh-TW, zh-CN, zh)
// are all treated as "Chinese" so we don't produce a redundant second track.
// isTraditional reports whether a language tag targets a Traditional Chinese variant.
func isTraditional(lang string) bool {
	l := strings.ToLower(lang)
	return strings.Contains(l, "hant") || strings.Contains(l, "zh-tw") || strings.Contains(l, "zh-hk") || l == "zh"
}

func sameLanguage(a, b string) bool {
	if a == b {
		return true
	}
	normalize := func(s string) string {
		s = strings.ToLower(s)
		// All Chinese variants collapse to "zh"
		switch s {
		case "zh", "zh-hans", "zh-hant", "zh-cn", "zh-tw", "zh-hk", "zh-sg":
			return "zh"
		}
		return s
	}
	return normalize(a) == normalize(b)
}

type PlayerService struct {
	mpv             *mpv.MPV
	currentURL      string
	currentVideoID  string
	currentInfo     *yt.VideoInfo
	currentPage     int
	originPage      string
	playbackMode    PlaybackMode
	// nativeOnly restricts the stream list to DASH (fMP4/WebM) formats, which
	// the Native front end can describe in a virtual MPD. HLS playlists are
	// unusable there.
	nativeOnly bool
	externalCmd     *exec.Cmd
	// externalIdle is true when the external mpv was launched in idle mode
	// (window open, no file loaded) so it can appear instantly; the stream is
	// then pushed to it via IPC. ipcPipe/ipcConn hold that IPC channel.
	externalIdle bool
	ipcPipe      string
	ipcConn      *os.File
	streamIdx       int
	streamList      []yt.SelectedStream
	audioCandidates []yt.Format
	cdAttempts      int
	lastError       error
	playMu          sync.Mutex
	mainHWND        uintptr
	videoAreaFx, videoAreaFy, videoAreaFw, videoAreaFh float64
	videoAreaSet                                       bool
	embedFollowMu  sync.Mutex
	embedFollow    bool
	embedFollowGen int
	mpvFullscreen bool
	playGen       uint64
	page          *mygo.Page
	uiPlayerOpen  bool
	audioDelay    float64 // seconds, clamped to ±10

	subMu   sync.Mutex
	subTracks []yt.Subtitle  // one preferred track per language
	subFiles  map[string]string // language -> local .vtt path (fetched)
	subText map[string]string // language -> WebVTT text (direct GET)
	subDir  string
	subCur  string // currently selected language
	subFetchCh map[string]chan struct{} // language -> in-flight download (dedup)

	cookieFileMu   sync.Mutex
	cookieFile     string
	cookieFileReady bool
	cookieHeaderVal   string
	cookieHeaderReady bool
}

// audioDelayLimit bounds manual audio-delay adjustment (sync correction).
const audioDelayLimit = 10.0 // seconds
const audioDelayStep  = 0.1  // 100ms per keypress / slider tick

// Subtitle languages fetched by the "one-key" selection download. Manual subs
// use manualSubLangs; auto (AI) captions use autoSubLangs. Tune as needed.
var (
	manualSubLangs = []string{"zh-Hant", "en", "ja"}
	autoSubLangs   = []string{"zh-Hant", "en", "ja", "es"}
)

// subLangNames gives a friendly display name per language code.
var subLangNames = map[string]string{
	"zh-Hant": "繁體中文",
	"zh-TW":   "繁體中文",
	"zh-Hans": "簡體中文",
	"zh-CN":   "簡體中文",
	"en":      "English",
	"ja":      "日本語",
	"es":      "Español",
}

func (p *PlayerService) SetPage(page *mygo.Page) {
	p.page = page
}

func NewPlayerService() (*PlayerService, error) {
	cfg, _ := config.Load()
	return &PlayerService{
		playbackMode: parsePlaybackMode(cfg.PlaybackMode),
	}, nil
}

func (p *PlayerService) ensureMPV() (*mpv.MPV, error) {
	if p.mpv != nil {
		return p.mpv, nil
	}
	m, err := mpv.Create()
	if err != nil {
		return nil, err
	}
	cfg, _ := config.Load()
	_ = m.SetOptionString("vo", cfg.VORenderer)
	hwdec := cfg.Hwdec
	if hwdec == "" {
		hwdec = "d3d11va-copy"
	}
	_ = m.SetOptionString("hwdec", hwdec)
	_ = m.SetOptionFlag("keep-open", true)
	_ = m.SetOptionFlag("idle", true)
	_ = m.SetOptionFlag("input-default-bindings", true)
	_ = m.SetOptionFlag("input-vo-keyboard", true)
	_ = m.SetOptionFlag("osc", true)
	_ = m.SetOptionString("osc-window-controls", "no")
	_ = m.SetOptionString("user-agent", browserUA)
	_ = m.SetOptionString("referrer", youtubeReferer)
	_ = m.SetOptionString("volume", strconv.FormatFloat(cfg.Volume, 'f', -1, 64))
	_ = m.SetOptionFlag("mute", false)
	_ = m.SetOptionString("ytdl", "no")
	_ = m.SetOptionString("stream-lavf-o", "reconnect=1,reconnect_streamed=1,reconnect_delay_max=5")
	_ = m.SetOptionString("demuxer-max-bytes", "50MiB")
	_ = m.SetOptionString("ao", "wasapi")
	_ = m.SetOptionString("force-window", "yes")
	_ = m.SetOptionString("ontop", "no")
	_ = m.SetOptionString("title", mpvWindowTitle)
	// Subtitle styling. Fixed rendering options:
	_ = m.SetOptionFlag("sub-bold", true)
	_ = m.SetOptionString("sub-border-size", "1.5")
	_ = m.SetOptionString("sub-border-color", "#FF000000")
	_ = m.SetOptionString("sub-border-style", "background-box")
	_ = m.SetOptionString("sub-align-x", "center")
	_ = m.SetOptionString("sub-align-y", "bottom")
	_ = m.SetOptionString("sub-margin-y", "10")
	_ = m.SetOptionString("sub-shadow-offset", "0")
	// User appearance from Settings (字幕設定 → 字幕外觀). This reaches the
	// EMBEDDED mpv only — the external mpv is driven by the user's own
	// mpv.conf, so we don't push these onto it. Fall back to sane defaults
	// when a field is unset.
	//
	// Position: our settings "pos" is 0=bottom..100=top (same as the native CSS
	// overlay), but mpv's sub-pos is 0=top..100=bottom, so we invert it.
	ss := cfg.SubtitleStyle
	subFont := "Microsoft JhengHei"
	subSize := "1.0" // mpv sub-font-size is a multiplier of its default (1.0 = normal)
	subColor := "#FFFFFF"
	subAlpha := "8C" // ~55% background (matches the native default)
	subPos := ""    // empty → keep sub-align-y=bottom (line above); only override when pos>0
	if ss.Font != "" {
		// 字體名含 ? 或連續亂碼時視為損毀（DirectWrite 本地化名寫進 JSON 後
		// 編碼異常），fallback 到微軟正黑體，避免 mpv 找不到字體而顯示極小黑點。
		if strings.Contains(ss.Font, "?") {
			log.Printf("[player] subtitle font %q looks corrupted (contains ?); falling back to %q", ss.Font, subFont)
		} else {
			subFont = ss.Font
		}
	}
	if ss.Size > 0 {
		// Use the px value directly as the mpv multiplier; mpv's base sub
		// font is ~1px so 40 → 40x gives a readable size at 1080p.
		subSize = fmt.Sprintf("%.2f", float64(ss.Size))
	}
	if ss.Color != "" {
		subColor = "#FF" + strings.ToUpper(strings.TrimPrefix(ss.Color, "#"))
	}
	if ss.Bg >= 0 {
		subAlpha = fmt.Sprintf("%02X", (ss.Bg*255+50)/100)
	}
	if ss.Pos > 0 {
		subPos = strconv.Itoa(100 - ss.Pos) // invert: our 0=bottom → mpv bottom
	}
	// Set subtitle options via mpv_set_option_string (pre-init) so they are
	// available when mpv_initialize runs. Some builds reset these during init,
	// so we re-apply them via the "set" command right after Initialize below.
	_ = m.SetOptionString("sub-font", subFont)
	_ = m.SetOptionString("sub-font-size", subSize)
	_ = m.SetOptionString("sub-color", subColor)
	_ = m.SetOptionString("sub-back-color", "#"+subAlpha+"000000")
	_ = m.SetOptionString("sub-shadow-color", "#"+subAlpha+"000000")
	if subPos != "" {
		_ = m.SetOptionString("sub-pos", subPos)
	}
	// Diagnostic: what we actually ask mpv to render with, so a "font won't
	// change" report can be cross-checked against whether mpv found that font.
	log.Printf("[player] mpv subtitle style -> sub-font=%q sub-font-size=%s sub-color=%s sub-back-color=#%s000000 sub-pos=%q",
		subFont, subSize, subColor, subAlpha, subPos)
	if err := m.Initialize(); err != nil {
		m.Destroy()
		return nil, err
	}
	// Re-apply subtitle options post-init: mpv may reset sub-* values to
	// defaults during mpv_initialize. YTDual (Rust) sets them after init,
	// which is why it doesn't have this problem.
	_ = m.Command("set", "sub-font", subFont)
	_ = m.Command("set", "sub-font-size", subSize)
	_ = m.Command("set", "sub-color", subColor)
	_ = m.Command("set", "sub-back-color", "#"+subAlpha+"000000")
	_ = m.Command("set", "sub-shadow-color", "#"+subAlpha+"000000")
	if subPos != "" {
		_ = m.Command("set", "sub-pos", subPos)
	}
	_ = m.Command("keybind", "MBTN_LEFT_DBL", "ignore")
	_ = m.Command("keybind", "ESC", "script-message ytgo-escape")
	_ = m.Command("keybind", "q", "ignore")
	_ = m.Command("keybind", "f", "ignore")
	_ = m.Command("set", "mute", "no")
	_ = m.SetVolume(cfg.Volume)
	_ = m.Command("keybind", "MBTN_LEFT", "cycle pause")
	// Left/right arrows seek; up/down adjust volume. (Audio-delay is done via
	// its own slider, not the arrows, so they don't fight the sliders.)
	_ = m.Command("keybind", "LEFT", "seek -10")
	_ = m.Command("keybind", "RIGHT", "seek 10")
	_ = m.Command("keybind", "UP", "add volume 5")
	_ = m.Command("keybind", "DOWN", "add volume -5")
	go p.watchMPVEvents(m)
	p.mpv = m
	return m, nil
}

// destroyMPVLocked fully tears down the embedded native mpv instance and its
// window. Unlike Stop (which keeps the idle instance for reuse), this closes
// the HWND so it can no longer cover the Native surface. Safe to call when
// p.mpv is nil. After this, the next internal-mode playback re-creates mpv
// lazily via ensureMPV. Caller must hold p.playMu.
func (p *PlayerService) destroyMPVLocked() {
	if p.mpv != nil {
		p.mpv.Destroy()
		p.mpv = nil
	}
	// Stop the follow loop so it stops trying to reposition the (now gone) window.
	p.embedFollowMu.Lock()
	p.embedFollow = false
	p.embedFollowGen++
	p.embedFollowMu.Unlock()
	hideMPVWindow()
}

// destroyMPV is the locking wrapper for callers that don't hold p.playMu.
func (p *PlayerService) destroyMPV() {
	p.playMu.Lock()
	defer p.playMu.Unlock()
	p.destroyMPVLocked()
}

func (p *PlayerService) watchMPVEvents(m *mpv.MPV) {
	for {
		ev := m.WaitEvent(0.5)
		if ev == nil {
			continue
		}
		if ev.Type() == mpv.EventShutdown {
			return
		}
		if ev.Type() != mpv.EventClientMessage {
			continue
		}
		args := ev.ClientMessageArgs()
		if len(args) == 0 {
			continue
		}
		switch args[0] {
		case "ytgo-escape":
			p.embedFollowMu.Lock()
			open := p.uiPlayerOpen
			p.embedFollowMu.Unlock()
			if !open || p.page == nil {
				continue
			}
			if _, err := p.page.Eval("if (window.closePlayer) window.closePlayer();"); err != nil {
				log.Printf("[player] failed to forward ESC to UI: %v", err)
			}
		}
	}
}

// nudgeAudioDelay shifts the audio-delay by one 100ms step in the given
// direction (sign -1 or +1) and applies it to the active player.
func (p *PlayerService) nudgeAudioDelay(sign int) {
	next := p.audioDelay + float64(sign)*audioDelayStep
	if err := p.setAudioDelayClamped(next); err != nil {
		log.Printf("[player] audio-delay nudge failed: %v", err)
	}
}

func parsePlaybackMode(s string) PlaybackMode {
	switch s {
	case "mpv", "vlc":
		return PlaybackExternalMPV
	case "native", "shaka":
		return PlaybackNative
	default:
		return PlaybackInternal
	}
}

func (p *PlayerService) SetPlaybackMode(mode PlaybackMode) {
	p.playbackMode = mode
}

func (p *PlayerService) SetMainHWND(h uintptr) {
	p.mainHWND = h
}

func (p *PlayerService) EmbedVideoArea(fx, fy, fw, fh float64) {
	p.embedFollowMu.Lock()
	p.videoAreaFx, p.videoAreaFy, p.videoAreaFw, p.videoAreaFh = fx, fy, fw, fh
	p.videoAreaSet = true
	if !p.embedFollow {
		p.embedFollow = true
		p.embedFollowGen++
		gen := p.embedFollowGen
		mainHWND := p.mainHWND
		go p.embedFollowLoop(gen, mainHWND)
	}
	p.embedFollowMu.Unlock()
}

func (p *PlayerService) currentPlayGen() uint64 {
	p.embedFollowMu.Lock()
	defer p.embedFollowMu.Unlock()
	return p.playGen
}

func (p *PlayerService) currentVideoArea(mainHWND, hwnd uintptr) (int32, int32, int32, int32) {
	if p.mpvFullscreen {
		return fullscreenScreen(hwnd, mainHWND)
	}
	if p.videoAreaSet {
		return videoAreaScreen(mainHWND, p.videoAreaFx, p.videoAreaFy, p.videoAreaFw, p.videoAreaFh)
	}
	return videoRegionScreen(mainHWND)
}

func (p *PlayerService) embedFollowLoop(gen int, mainHWND uintptr) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		<-ticker.C
		p.embedFollowMu.Lock()
		if gen != p.embedFollowGen || !p.embedFollow {
			p.embedFollowMu.Unlock()
			return
		}
		hwnd := findMPVWindow()
		left, top, w, h := p.currentVideoArea(mainHWND, hwnd)
		full := p.mpvFullscreen
		p.embedFollowMu.Unlock()
		if hwnd != 0 {
			repositionMPVWindow(hwnd, left, top, w, h, full)
		}
	}
}

func (p *PlayerService) Play(ctx context.Context, videoID string, aid, cid int64, page int) error {
	p.playMu.Lock()
	defer p.playMu.Unlock()

	t0 := time.Now()

	p.embedFollowMu.Lock()
	p.playGen++
	p.embedFollowMu.Unlock()

	if p.ipcConn != nil {
		_ = p.ipcConn.Close()
		p.ipcConn = nil
	}
	if p.externalCmd != nil && p.externalCmd.Process != nil {
		_ = p.externalCmd.Process.Kill()
	}
	p.externalCmd = nil
	p.externalIdle = false
	p.ipcPipe = ""

	cfg, _ := config.Load()
	cookies := configCookies(cfg)

	p.currentVideoID = videoID
	p.currentPage = page
	p.originPage = fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID)
	p.streamIdx = 0
	p.cdAttempts = 0

	mode := parsePlaybackMode(cfg.PlaybackMode)
	p.playbackMode = mode
	log.Printf("[player] Play %s playback_mode=%q page=%d", videoID, cfg.PlaybackMode, page)

	if mode == PlaybackExternalMPV {
		// Open the mpv window instantly (idle) so it appears before the stream
		// is resolved; the stream is pushed in via IPC once the URL is ready.
		if err := p.openExternalIdle(); err != nil {
			log.Printf("[player] idle mpv launch failed, will use direct-launch fallback: %v", err)
			p.externalIdle = false
		} else {
			p.externalIdle = true
		}
	} else if mode == PlaybackNative {
		// Native plays in the DOM <video> inside the main WebView. The two
		// backends are mutually exclusive: fully destroy any lingering native
		// mpv window (idle + keep-open) so it cannot cover the Native surface.
		p.destroyMPVLocked()
		p.externalIdle = false
	}
	// Native can only describe DASH (fMP4/WebM) media in its virtual MPD;
	// restrict the tier list to DASH formats in that mode.
	p.nativeOnly = mode == PlaybackNative

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		info, err := yt.GetVideoInfo(ctx, videoID, cookies)
		if err != nil {
			lastErr = err
			if isUnavailableVideo(err) {
				break
			}
			time.Sleep(400 * time.Millisecond)
			continue
		}
		// Play already holds p.playMu (locked at entry); set directly. A
		// second Lock() here would deadlock this goroutine (Go Mutex is not
		// reentrant), which is exactly why playback wedged across every mode.
		p.currentInfo = info

		// While the stream loads (often ~10s for yt-dlp), index the subtitle
		// tracks (free — URLs already in the video info) and pre-fetch just the
		// top one so subtitle selection in the internal player is quick.
		// Live streams have no subtitles, so skip the fetch entirely and clear
		// any stale tracks from a previous video.
		if info.IsLive {
			p.subMu.Lock()
			p.subTracks = nil
			p.subFiles = make(map[string]string)
			p.subText = make(map[string]string)
			p.subCur = ""
			p.subFetchCh = make(map[string]chan struct{})
			p.subMu.Unlock()
		} else if mode == PlaybackInternal || mode == PlaybackNative || mode == PlaybackExternalMPV {
			p.indexSubtitles(context.Background(), info)
		}

		var sl []yt.SelectedStream
		if info.IsLive {
			// Live is a special case: the default web client's format list is
			// video-only (no audio). A mobile client returns combined
			// video+audio (muxed) formats — play the highest-res combined
			// tier, whose single stream carries both picture and sound. The
			// embedded mpv plays that reliably; a separate second live source
			// does not attach. VOD is intentionally left on the path below.
			if alt, aerr := yt.GetVideoInfoClient(ctx, videoID, cookies, "android"); aerr == nil && yt.HasAudio(alt) {
				sl, err = p.buildStreamList(alt, cfg)
				log.Printf("[player] live: android-client combined tiers (%d)", len(sl))
			}
			if len(sl) == 0 {
				// Secondary fallback: separate video+audio URLs ("-f bv+ba/b -g").
				// External mpv merges them via --audio-file; the embedded player
				// may not attach a second live source.
				if su, uerr := yt.GetStreamURLs(ctx, videoID, cookies, 0); uerr == nil && su.VideoURL != "" {
					sl = []yt.SelectedStream{{
						VideoID:      info.ID,
						Title:        info.Title,
						Duration:     info.Duration,
						VideoURL:     su.VideoURL,
						AudioURL:     su.AudioURL,
						VideoCodec:   "auto",
						IsDASH:       su.AudioURL != "",
						AudioFileMerge: su.AudioURL != "",
					}}
					log.Printf("[player] live: separate video+audio via selector (audio=%v)", su.AudioURL != "")
				}
			}
		} else {
			// VOD: choose quality tiers from the format list (unchanged path).
			sl, err = p.buildStreamList(info, cfg)
		}
		if len(sl) == 0 {
			if err == nil {
				err = fmt.Errorf("no playable streams")
			}
			lastErr = err
			break
		}
		p.streamList = sl
		p.streamIdx = 0
		log.Printf("[player] stream list built in %s (%d streams)", time.Since(t0), len(sl))

		// Explicit playback-selection summary so a bug can be diagnosed from the
		// log alone: which video + audio tier was chosen and where it will play.
		s0 := sl[0]
		where := "DOM <video>/<audio> in the native page"
		switch mode {
		case PlaybackInternal:
			where = "embedded mpv window"
		case PlaybackExternalMPV:
			where = "external mpv process"
		}
		log.Printf("[player] SELECT video=%dx%d %s (%s) audio=%s dash=%v audioMerge=%v dur=%.0fs -> %s",
			s0.Height, s0.Width, s0.VideoCodec, s0.VideoURL, s0.AudioCodec,
			s0.IsDASH, s0.AudioFileMerge, s0.Duration, where)

		if err := p.verifyStream(ctx, attempt); err != nil {
			lastErr = err
			continue
		}
		if err := p.playCurrentStream(ctx); err != nil {
			lastErr = err
			continue
		}
		if mode == PlaybackInternal {
			p.embedFollowMu.Lock()
			p.uiPlayerOpen = true
			p.embedFollowMu.Unlock()
		}
		// Auto subtitle for BOTH internal and external mpv: attach the ASR
		// original first, then push the merged dual subtitle once translation
		// completes (so the external mpv shows subtitles too). Native/Shaka
		// uses the DOM overlay instead. Recovered so a subtitle bug can't take
		// the whole app down.
		if mode == PlaybackInternal || mode == PlaybackExternalMPV {
			go func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("[player] autoEnableSubtitle panic (recovered): %v", r)
					}
				}()
				p.autoEnableSubtitle(context.Background(), info)
			}()
		}
		log.Printf("[player] Play %s done in %s (streams=%d, idx=%d)",
			videoID, time.Since(t0).Round(time.Millisecond), len(p.streamList), p.streamIdx)
		return nil
	}

	if lastErr != nil {
		// We opened an idle mpv window but never loaded a video; close it so a
		// stray empty window doesn't linger.
		if p.externalIdle {
			p.shutdownExternal()
		}
		if isUnavailableVideo(lastErr) {
			return fmt.Errorf("影片無效或已被移除")
		}
		return lastErr
	}
	return nil
}

func configCookies(cfg *config.Config) map[string]string {
	cookies := make(map[string]string)
	for k, v := range cfg.CookiesAll {
		if v != "" {
			cookies[k] = v
		}
	}
	return cookies
}

// isHLSPlaylist reports whether a format is an HLS (.m3u8) playlist or
// another non-DASH protocol rather than a single-file DASH media (fMP4 /
// WebM). Native's virtual MPD can only describe single-file media, so these
// are excluded in Native mode. Note the HLS protocol is "m3u8_native" (or
// "m3u8") while the DASH single-file formats use protocol "https"/"http".
func isHLSPlaylist(f yt.Format) bool {
	if strings.Contains(f.Protocol, "m3u8") {
		return true
	}
	if f.Ext == "m3u8" {
		return true
	}
	if strings.HasSuffix(f.URL, ".m3u8") {
		return true
	}
	if strings.Contains(f.Protocol, "mhtml") {
		return true
	}
	return false
}

func (p *PlayerService) buildStreamList(info *yt.VideoInfo, cfg *config.Config) ([]yt.SelectedStream, error) {
	videoFormats := make([]yt.Format, 0)
	audioFormats := make([]yt.Format, 0)
	muxedFormats := make([]yt.Format, 0) // video + audio in a single file
	// Diagnostic: log the protocol/ext distribution so we can confirm which
	// formats are actually DASH (fMP4/WebM single-file) vs HLS playlists.
	if p.nativeOnly {
		protoCount := map[string]int{}
		for i := range info.Formats {
			f := &info.Formats[i]
			key := f.Protocol + "/" + f.Ext
			protoCount[key]++
		}
		log.Printf("[player][native] format protocol/ext distribution: %v", protoCount)
	}
	for i := range info.Formats {
		f := &info.Formats[i]
		// Native mode can only consume single-file DASH media (fMP4 / WebM).
		// HLS playlists (.m3u8) cannot be described in the virtual MPD, so
		// drop them. (The IsDASH flag is unreliable: DASH formats carry
		// protocol "http", so we exclude HLS by protocol/ext/URL instead.)
		if p.nativeOnly && isHLSPlaylist(*f) {
			continue
		}
		if f.HasVideo && f.HasAudio {
			muxedFormats = append(muxedFormats, *f)
		} else if f.HasVideo && !f.HasAudio {
			videoFormats = append(videoFormats, *f)
		} else if !f.HasVideo && f.HasAudio {
			// audio-only
			audioFormats = append(audioFormats, *f)
		}
	}

	if info.IsLive {
		log.Printf("[player][live] %s: %d raw fmts | muxed=%d video-only=%d audio-only=%d",
			info.ID, len(info.Formats), len(muxedFormats), len(videoFormats), len(audioFormats))
		for i := range info.Formats {
			f := &info.Formats[i]
			log.Printf("    fmt=%s %q v=%q a=%q %dx%d proto=%s dash=%v",
				f.FormatID, f.FormatNote, f.VCodec, f.ACodec, f.Width, f.Height, f.Protocol, f.IsDASH)
		}
	}

	// Live streams deliver audio+video in a single combined stream (HLS), not
	// the video-only + audio-only DASH split used for VOD. Picking a video-only
	// tier for a live silently drops the sound, so force the combined tiers.
	if info.IsLive && len(muxedFormats) > 0 {
		videoFormats = muxedFormats
	}

	// Fall back to combined (video+audio) formats when there are no
	// separate DASH streams.
	if len(videoFormats) == 0 && len(muxedFormats) > 0 {
		videoFormats = muxedFormats
	}

	if len(videoFormats) == 0 {
		return nil, fmt.Errorf("no video streams")
	}

	internal := p.playbackMode == PlaybackInternal
	sortFormats(videoFormats, cfg.PreferQuality, cfg.PreferCodec)
	sortAudioFormats(audioFormats)
	// Multi-audio videos (e.g. Japanese news with an English auto-dub) sort
	// the dub first by bandwidth; promote the source-language track so
	// topAudio, audioCandidates and AudioBackup all start at the right one.
	audioFormats = yt.PromoteSourceAudio(audioFormats, info.Language)
	p.audioCandidates = audioFormats

	var topAudio yt.Format
	if len(audioFormats) > 0 {
		topAudio = audioFormats[0]
		log.Printf("[player] audio pick: id=%s lang=%q note=%q (sourceLang=%q)",
			topAudio.FormatID, topAudio.Language, topAudio.FormatNote, info.Language)
	}

	// One entry per distinct video quality tier (dedup by resolution + codec).
	seen := map[string]bool{}
	streams := make([]yt.SelectedStream, 0, len(videoFormats))
	for i := range videoFormats {
		v := videoFormats[i]
		key := fmt.Sprintf("%dx%d-%s", v.Width, v.Height, v.VCodec)
		if seen[key] {
			continue
		}
		seen[key] = true
		// A combined (video+audio) format carries its own audio codec; a
		// separate DASH tier gets the audio from topAudio.
		audioCodec := topAudio.ACodec
		if v.HasAudio && audioCodec == "" {
			audioCodec = v.ACodec
		}
		streams = append(streams, yt.SelectedStream{
			VideoID:    info.ID,
			Title:      info.Title,
			Duration:   info.Duration,
			VideoURL:   v.URL,
			AudioURL:   topAudio.URL,
			Width:      v.Width,
			Height:     v.Height,
			VideoCodec: v.VCodec,
			AudioCodec: audioCodec,
			IsDASH:     v.IsDASH || topAudio.IsDASH,
		})
	}

	// Cap the retry list to a few tiers.
	const maxTiers = 8
	if len(streams) > maxTiers {
		streams = streams[:maxTiers]
	}

	// Highest resolution first, then most-compatible codec. The bundled libmpv
	// is a full build (decodes AV1/HEVC), so resolution is the top priority in
	// both internal and external modes.
	sort.SliceStable(streams, func(i, j int) bool {
		if streams[i].Height != streams[j].Height {
			return streams[i].Height > streams[j].Height
		}
		return codecCompatRank(streams[i].VideoCodec) < codecCompatRank(streams[j].VideoCodec)
	})

	// A top tier without audio means no sound. If some lower tier has audio,
	// promote it to the front so the video actually has sound.
	hasAudio := func(s yt.SelectedStream) bool { return s.AudioCodec != "" || s.AudioURL != "" }
	if len(streams) > 0 && !hasAudio(streams[0]) {
		for i := range streams {
			if hasAudio(streams[i]) {
				streams[0], streams[i] = streams[i], streams[0]
				break
			}
		}
	}

	// Alternate audio URLs for runtime fallback.
	var altAudio []string
	for _, a := range audioFormats {
		if a.URL != "" {
			altAudio = append(altAudio, a.URL)
		}
	}
	for i := range streams {
		streams[i].AudioBackup = append([]string{}, altAudio...)
	}

	log.Printf("[player] built %d tiers; top=%dx%d v=%s audio=%q altAudio=%d (live=%v internal=%v)",
		len(streams), streams[0].Width, streams[0].Height, streams[0].VideoCodec, streams[0].AudioCodec, len(streams[0].AudioBackup), info.IsLive, internal)
	return streams, nil
}

func sortFormats(formats []yt.Format, preferQuality int, preferCodec string) {
	codecRank := func(codec string) int {
		c := strings.ToLower(codec)
		switch {
		case strings.Contains(c, "av01"), strings.Contains(c, "av1"):
			return 0
		case strings.Contains(c, "hev1"), strings.Contains(c, "h265"):
			return 1
		case strings.Contains(c, "avc1"), strings.Contains(c, "h264"):
			return 2
		default:
			return 3
		}
	}

	sort.SliceStable(formats, func(i, j int) bool {
		fi, fj := formats[i], formats[j]
		// Prefer a tier at or below the target quality; only go above when
		// nothing fits. This stops a higher-res AV1 tier (e.g. 1440P) from
		// beating a lower-res AVC tier (e.g. 720P) when preferQuality=1080.
		iBelow := fi.Height <= preferQuality
		jBelow := fj.Height <= preferQuality
		if iBelow != jBelow {
			return iBelow
		}
		heightDiffI := abs(fi.Height - preferQuality)
		heightDiffJ := abs(fj.Height - preferQuality)
		if heightDiffI != heightDiffJ {
			return heightDiffI < heightDiffJ
		}
		ri, rj := codecRank(fi.VCodec), codecRank(fj.VCodec)
		if ri != rj {
			return ri < rj
		}
		return fi.Bandwidth > fj.Bandwidth
	})
}

func sortAudioFormats(formats []yt.Format) {
	codecPref := func(c string) int {
		cl := strings.ToLower(c)
		if strings.Contains(cl, "opus") { return 0 }
		if strings.Contains(cl, "aac") || strings.Contains(cl, "mp4a") { return 1 }
		return 2
	}

	sort.SliceStable(formats, func(i, j int) bool {
		fi, fj := formats[i], formats[j]
		if codecPref(fi.ACodec) != codecPref(fj.ACodec) {
			return codecPref(fi.ACodec) < codecPref(fj.ACodec)
		}
		return fi.Bandwidth > fj.Bandwidth
	})
}

func codecCompatRank(codecs string) int {
	c := strings.ToLower(codecs)
	switch {
	case strings.Contains(c, "avc1"), strings.Contains(c, "h264"):
		return 0
	case strings.Contains(c, "hev1"), strings.Contains(c, "h265"):
		return 1
	case strings.Contains(c, "av01"), strings.Contains(c, "av1"):
		return 2
	default:
		return 3
	}
}

func abs(x int) int {
	if x < 0 { return -x }
	return x
}

func (p *PlayerService) verifyStream(ctx context.Context, audioOffset int) error {
	if len(p.streamList) == 0 {
		return fmt.Errorf("no streams")
	}

	audioURL := findProbedURL(ctx, p.audioCandidates, audioOffset)

	for i, s := range p.streamList {
		if u := probeVideo(ctx, s); u != "" {
			s.VideoURL = u
			s.AudioURL = audioURL
			p.streamList[i] = s
			p.streamIdx = i
			return nil
		}
	}

	p.streamList[0].AudioURL = audioURL
	p.streamIdx = 0
	return nil
}

func probeVideo(ctx context.Context, s yt.SelectedStream) string {
	if fastProbe(ctx, s.VideoURL) {
		return s.VideoURL
	}
	for _, b := range s.VideoBackup {
		if fastProbe(ctx, b) {
			return b
		}
	}
	return ""
}

func fastProbe(ctx context.Context, urlStr string) bool {
	if urlStr == "" {
		return false
	}
	client := yt.NewClient()
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := client.R().
		SetContext(probeCtx).
		SetHeader("Range", "bytes=0-2047").
		Get(urlStr)
	if err != nil {
		return false
	}
	return resp.StatusCode() == 200 || resp.StatusCode() == 206
}

func findProbedURL(ctx context.Context, audios []yt.Format, offset int) string {
	for idx := offset; idx < len(audios); idx++ {
		a := audios[idx]
		if a.URL == "" {
			log.Printf("[player] audio probe: candidate %d/%d lang=%q note=%q skip (empty url)",
				idx, len(audios), a.Language, a.FormatNote)
			continue
		}
		if fastProbe(ctx, a.URL) {
			log.Printf("[player] audio probe: candidate %d/%d lang=%q note=%q ok",
				idx, len(audios), a.Language, a.FormatNote)
			return a.URL
		}
		log.Printf("[player] audio probe: candidate %d/%d lang=%q note=%q FAIL",
			idx, len(audios), a.Language, a.FormatNote)
	}
	if len(audios) > 0 {
		log.Printf("[player] audio probe: no working candidate (offset=%d total=%d)",
			offset, len(audios))
	}
	return ""
}

func isUnavailableVideo(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "Video unavailable") ||
		strings.Contains(err.Error(), "404") ||
		strings.Contains(err.Error(), "已被移除") ||
		strings.Contains(err.Error(), "does not exist")
}

func (p *PlayerService) playCurrentStream(ctx context.Context) error {
	if p.streamIdx >= len(p.streamList) {
		return fmt.Errorf("exhausted all streams, last error: %v", p.lastError)
	}

	stream := p.streamList[p.streamIdx]
	p.currentURL = stream.VideoURL

	// The idle mpv is reused across videos: clear any subtitle track left over
	// from the previous video so the new one starts subtitle-free.
	p.clearSubtitles()

	var err error
	switch p.playbackMode {
	case PlaybackInternal:
		err = p.playInternal(stream)
	case PlaybackExternalMPV:
		if p.externalIdle {
			// The mpv window is already open (idle); push the stream in via IPC
			// so it appears instantly. If IPC fails, fall back to a direct launch.
			if ferr := p.feedExternalStream(stream); ferr == nil {
				err = nil
			} else {
				log.Printf("[player] IPC feed failed (%v); falling back to direct launch", ferr)
				p.shutdownExternal()
				err = p.playExternal("mpv", stream)
			}
		} else {
			err = p.playExternal("mpv", stream)
		}
	}

	if err != nil {
		p.lastError = err
		return p.tryNextStream(ctx)
	}

	p.cdAttempts = 0
	return nil
}

func (p *PlayerService) playInternal(stream yt.SelectedStream) error {
	m, err := p.ensureMPV()
	if err != nil {
		return err
	}
	cfg, _ := config.Load()
	_ = m.Command("set", "mute", "no")
	_ = m.SetVolume(cfg.Volume)
	if stream.IsDASH && stream.AudioURL != "" {
		t0 := time.Now()
		if err := m.Command("loadfile", stream.VideoURL, "replace"); err != nil {
			return err
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			idle, err := m.GetPropertyFlag("idle")
			if err == nil && !idle {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		gen := p.currentPlayGen()
		go p.embedNow(gen)
		if err := m.Command("audio-add", stream.AudioURL, "select"); err != nil {
			return err
		}
		log.Printf("[player] stream ready in %s", time.Since(t0))
		go func(mp *mpv.MPV) {
			time.Sleep(3 * time.Second)
			if v, err := mp.GetPropertyString("hwdec-current"); err == nil {
				log.Printf("[player] hwdec-current=%s", v)
			}
		}(m)
		return nil
	}
	if err := m.Play(stream.VideoURL); err != nil {
		return err
	}
	gen := p.currentPlayGen()
	go p.embedNow(gen)
	return nil
}

func (p *PlayerService) embedNow(gen uint64) {
	p.embedFollowMu.Lock()
	if gen != p.playGen {
		p.embedFollowMu.Unlock()
		return
	}
	set := p.videoAreaSet
	fx, fy, fw, fh := p.videoAreaFx, p.videoAreaFy, p.videoAreaFw, p.videoAreaFh
	full := p.mpvFullscreen
	p.embedFollowMu.Unlock()
	mainHWND := p.mainHWND
	if !embedMPVWindow(mainHWND, set, fx, fy, fw, fh) {
		return
	}
	p.embedFollowMu.Lock()
	stale := gen != p.playGen
	p.embedFollowMu.Unlock()
	if stale {
		hideMPVWindow()
		return
	}
	if full {
		if hwnd := findMPVWindow(); hwnd != 0 {
			fullscreenMPVWindow(hwnd, mainHWND)
		}
	}
}

// resolvePlayerPath finds the external player executable, preferring the
// user-configured path, then auto-detection, then a bare name on PATH.
func (p *PlayerService) resolvePlayerPath(cfg *config.Config, playerName string) string {
	playerPath := cfg.MpvPath
	if playerPath == "" {
		playerPath = cfg.PlayerPath
	}
	if bare := playerPath == "" || (!strings.ContainsRune(playerPath, '\\') && !strings.ContainsRune(playerPath, '/')); bare {
		if found, err := FindPlayerExecutable(playerName); err == nil {
			playerPath = found
		} else if playerPath == "" {
			playerPath = playerName
		}
	}
	return playerPath
}

// openExternalIdle launches the external mpv in idle mode so its window appears
// instantly; the actual stream is pushed later via IPC (feedExternalStream).
func (p *PlayerService) openExternalIdle() error {
	cfg, _ := config.Load()
	playerPath := p.resolvePlayerPath(cfg, "mpv")

	args := []string{
		"--idle",
		"--force-window",
		"--user-agent=" + browserUA,
		"--referrer=" + youtubeReferer,
	}
	if pipe := ipcEndpoint(); pipe != "" {
		args = append(args, "--input-ipc-server="+pipe)
		p.ipcPipe = pipe
	}
	if cfg.PlayerArgs != "" {
		args = append(args, strings.Fields(cfg.PlayerArgs)...)
	}

	cmd := exec.Command(playerPath, args...)
	xproc.Hide(cmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start %q: %w", playerPath, err)
	}
	p.externalCmd = cmd
	return nil
}

// feedExternalStream pushes a resolved stream to the already-open idle mpv via
// its IPC channel: load the video, attach a separate DASH audio track, and make
// sure sound is audible.
func (p *PlayerService) feedExternalStream(stream yt.SelectedStream) error {
	if p.ipcConn == nil {
		conn, err := connectIPC(p.ipcPipe)
		if err != nil {
			return err
		}
		p.ipcConn = conn
	}
	if err := p.sendIPC("loadfile", stream.VideoURL, "replace"); err != nil {
		return err
	}
	// 讓 mpv 先把影片就緒再載入音訊，避免 audio-add 時 mpv 還在初始化
	time.Sleep(500 * time.Millisecond)
	if stream.IsDASH && stream.AudioURL != "" {
		// 依序嘗試 AudioBackup，直到某一個成功為止；全失敗才回傳 error
		// 讓上層 fallback 到 playExternal（用 --audio-file 啟動參數，較可靠）。
		audios := []string{stream.AudioURL}
		audios = append(audios, stream.AudioBackup...)
		var lastErr error
		for i, au := range audios {
			if au == "" {
				continue
			}
			if i == 0 {
				if err := p.sendIPC("audio-add", au, "select"); err == nil {
					if au != stream.AudioURL {
						log.Printf("[player] audio-add fallback: switched to backup %d (primary failed or was empty)", i)
					}
					lastErr = nil
					break
				} else {
					lastErr = err
					log.Printf("[player] audio-add %d/%d failed: %v", i+1, len(audios), err)
				}
			} else {
				if err := p.sendIPC("audio-add", au, "select"); err == nil {
					log.Printf("[player] audio-add backup %d/%d ok", i+1, len(audios))
					lastErr = nil
					break
				} else {
					lastErr = err
					log.Printf("[player] audio-add backup %d/%d failed: %v", i+1, len(audios), err)
				}
			}
		}
		if lastErr != nil {
			return fmt.Errorf("audio-add all failed: %w", lastErr)
		}
	}
	_ = p.sendIPC("set", "mute", "no")
	return nil
}

func (p *PlayerService) sendIPC(cmd string, args ...string) error {
	if p.ipcConn == nil {
		return fmt.Errorf("mpv IPC not connected")
	}
	payload, err := json.Marshal(map[string]any{"command": append([]string{cmd}, args...)})
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	_, err = p.ipcConn.Write(payload)
	return err
}

// shutdownExternal closes the IPC channel and stops the external process.
func (p *PlayerService) shutdownExternal() {
	if p.ipcConn != nil {
		_ = p.ipcConn.Close()
		p.ipcConn = nil
	}
	if p.externalCmd != nil && p.externalCmd.Process != nil {
		_ = p.externalCmd.Process.Kill()
	}
	p.externalCmd = nil
	p.externalIdle = false
}

// playExternal is the fallback: launch the external player directly with the
// URL as an argument (used when the idle/IPC path is unavailable).
func (p *PlayerService) playExternal(playerName string, stream yt.SelectedStream) error {
	cfg, _ := config.Load()
	playerPath := p.resolvePlayerPath(cfg, playerName)

	args := []string{
		"--user-agent=" + browserUA,
		"--referrer=" + youtubeReferer,
	}
	if cfg.PlayerArgs != "" {
		args = append(args, strings.Fields(cfg.PlayerArgs)...)
	}
	args = append(args, stream.VideoURL)
	if stream.IsDASH && stream.AudioURL != "" {
		args = append(args, "--audio-file="+stream.AudioURL)
	}

	cmd := exec.Command(playerPath, args...)
	xproc.Hide(cmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	p.externalCmd = cmd

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start %s at %q: %w", playerName, playerPath, err)
	}
	return nil
}

func (p *PlayerService) tryNextStream(ctx context.Context) error {
	if p.streamIdx >= len(p.streamList) {
		return fmt.Errorf("exhausted all streams, last error: %v", p.lastError)
	}
	stream := p.streamList[p.streamIdx]

	if len(stream.VideoBackup) > 0 && p.cdAttempts < 3 {
		p.currentURL = stream.VideoBackup[p.cdAttempts%len(stream.VideoBackup)]
		p.cdAttempts++
		time.Sleep(time.Duration(p.cdAttempts) * 500 * time.Millisecond)
		return p.playCurrentStream(ctx)
	}

	if len(stream.AudioBackup) > 0 && p.cdAttempts < 3 {
		p.cdAttempts++
		s := p.streamList[p.streamIdx]
		s.AudioURL = stream.AudioBackup[(p.cdAttempts-1)%len(stream.AudioBackup)]
		p.streamList[p.streamIdx] = s
		time.Sleep(time.Duration(p.cdAttempts) * 500 * time.Millisecond)
		return p.playCurrentStream(ctx)
	}

	p.streamIdx++
	p.cdAttempts = 0
	return p.playCurrentStream(ctx)
}

func (p *PlayerService) PlayURL(ctx context.Context, url string) error {
	p.currentURL = url
	switch p.playbackMode {
	case PlaybackInternal:
		m, err := p.ensureMPV()
		if err != nil {
			return err
		}
		return m.Play(url)
	case PlaybackExternalMPV:
		return p.playExternal("mpv", yt.SelectedStream{VideoURL: url})
	}
	return nil
}

func (p *PlayerService) Pause(ctx context.Context) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.Pause()
		}
	case PlaybackExternalMPV:
		if p.externalCmd != nil && p.externalCmd.Process != nil {
			return p.externalCmd.Process.Signal(os.Interrupt)
		}
	}
	return nil
}

func (p *PlayerService) Resume(ctx context.Context) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.Resume()
		}
	}
	return nil
}

func (p *PlayerService) TogglePause(ctx context.Context) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.TogglePause()
		}
	}
	return nil
}

func (p *PlayerService) Seek(ctx context.Context, seconds float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.Seek(seconds, "relative")
		}
	}
	return nil
}

func (p *PlayerService) SetVolume(ctx context.Context, volume float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.SetVolume(volume)
		}
	}
	return nil
}

func (p *PlayerService) SetSpeed(ctx context.Context, rate float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.SetSpeed(rate)
		}
	}
	return nil
}

func (p *PlayerService) SetAudioDelay(ctx context.Context, delay float64) error {
	return p.setAudioDelayClamped(delay)
}

// setAudioDelayClamped clamps to ±audioDelayLimit, stores the value, and
// applies it to the active internal mpv. Returns the applied (clamped) value.
func (p *PlayerService) setAudioDelayClamped(delay float64) error {
	if delay > audioDelayLimit {
		delay = audioDelayLimit
	}
	if delay < -audioDelayLimit {
		delay = -audioDelayLimit
	}
	// Round to the 100ms grid to avoid float drift from repeated nudges.
	// (math.Round handles negative values correctly; int64 truncation would
	// snap them toward 0, which is why the delay wouldn't go below 0.)
	delay = math.Round(delay*10) / 10
	p.audioDelay = delay
	if p.playbackMode == PlaybackInternal && p.mpv != nil {
		if err := p.mpv.SetAudioDelay(delay); err != nil {
			return err
		}
	}
	// Reflect the new value back into the UI so the slider/label stay in sync.
	if p.page != nil {
		if _, err := p.page.Eval(fmt.Sprintf("if (window.applyAudioDelay) window.applyAudioDelay(%f);", p.audioDelay)); err != nil {
			log.Printf("[player] audio-delay UI sync failed: %v", err)
		}
	}
	return nil
}

// ListSubtitles returns the subtitle tracks this video OFFERS (from the video
// info), so the UI can light up the languages the video actually has. Serving a
// chosen track is on-demand and browser-like (downloadSubtitleFile), so no
// pre-burst of yt-dlp is needed.
func (p *PlayerService) ListSubtitles(ctx context.Context) ([]yt.Subtitle, error) {
	p.subMu.Lock()
	defer p.subMu.Unlock()
	log.Printf("[player] ListSubtitles -> %d track(s) offered", len(p.subTracks))
	return p.subTracks, nil
}

// subAdd loads a subtitle file into the player, retrying briefly. Right after
// a new stream starts, mpv's demuxer may not be ready to accept a sub-add yet
// (the command errors out), so a short retry window makes it reliable — this is
// why the auto-enabled default subtitle used to silently fail while a later
// manual selection worked.
func (p *PlayerService) subAdd(m *mpv.MPV, path string) error {
	// Deselect the currently-visible subtitle first. The idle mpv is reused
	// across videos, so a sub track added for a previous video (or a prior
	// selection) would otherwise linger; setting "sub" to none hides it before
	// we add and select the new one. (This build lacks the "sub-select"
	// command, so use the "sub" property via "set".)
	_ = m.Command("set", "sub", "no")
	var lastErr error
	for i := 0; i < 5; i++ {
		if lastErr = m.Command("sub-add", path, "select"); lastErr == nil {
			return nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return lastErr
}

// clearSubtitles hides any subtitle tracks left over from a previous video in
// the reused idle mpv, so a new video starts subtitle-free until we enable one.
func (p *PlayerService) clearSubtitles() {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			_ = p.mpv.Command("set", "sub", "no")
		}
	case PlaybackExternalMPV:
		if p.externalIdle && p.ipcConn != nil {
			_ = p.sendIPC("set", "sub", "no")
		}
	}
}

// autoEnableSubtitle turns on the default subtitle — the reliable ASR original
// — and, when the "dual subtitle" setting is enabled with a distinct target
// language that has an ASR translation, shows them STACKED by merging the
// original + the &tlang= translation into one .vtt. Runs in background so it
// doesn't block video start.
func (p *PlayerService) autoEnableSubtitle(ctx context.Context, info *yt.VideoInfo) {
	origPath, asrLang, err := p.getASRSource(ctx, info)
	if err != nil {
		log.Printf("[player] %v", err)
		return
	}

	// Attach the original ASR subtitle immediately. A translation (LLM or tlang)
	// can take tens of seconds; the video must not be subtitle-less meanwhile.
	p.subMu.Lock()
	p.subCur = asrLang
	p.subMu.Unlock()
	p.subAddDirect(origPath)

	cfg, _ := config.Load()
	if cfg.DualSubtitle && cfg.DualTargetLang != "" && !sameLanguage(cfg.DualTargetLang, asrLang) {
		if path := p.buildTranslatorDualSubtitle(ctx, origPath, asrLang, cfg.DualTargetLang); path != "" {
			p.subMu.Lock()
			p.subCur = asrLang
			p.subMu.Unlock()
			p.subAddDirect(path)
			return
		}
		log.Printf("[player] translator dual subtitle failed, falling back to tlang")

		// Find the ASR track to get its base timedtext URL
		var asrTrack *yt.Subtitle
		for _, t := range info.AutomaticCaptions[asrLang] {
			if strings.Contains(strings.ToLower(t.Ext), "vtt") {
				asrTrack = &t
				break
			}
		}
		if asrTrack != nil {
			if transPath, err := p.getTranslationViaTlang(ctx, asrTrack, cfg.DualTargetLang); err == nil {
				if merged := p.buildDualSubtitle(origPath, transPath, asrLang, cfg.DualTargetLang); merged != "" {
					log.Printf("[player] dual subtitle enabled: %s + %s", asrLang, cfg.DualTargetLang)
					p.subMu.Lock()
					p.subCur = asrLang
					p.subMu.Unlock()
					p.subAddDirect(merged)
					return
				}
			}
			log.Printf("[player] translation %s unavailable; single ASR", cfg.DualTargetLang)
		}
	}
}

// getASRSource fetches the reliable ASR original (the "Original" caption).
// Returns local .vtt path and the ASR language code (e.g. "ja").
// If cfg.DefaultSubLang is set, searches for that language subtitle first
// (manual preferred, then auto), falling back to ASR if unavailable.
func (p *PlayerService) getASRSource(ctx context.Context, info *yt.VideoInfo) (string, string, error) {
	cfg, _ := config.Load()

	// User specified a default subtitle language: search manual first, then auto.
	if cfg.DefaultSubLang != "" {
		if list, ok := info.Subtitles[cfg.DefaultSubLang]; ok && len(list) > 0 {
			url := pickSubtitleURL(list)
			if url != "" {
				p.subMu.Lock()
				p.subTracks = append(p.subTracks, yt.Subtitle{Language: "m:" + cfg.DefaultSubLang, URL: url, IsAuto: false})
				p.subMu.Unlock()
				path := p.subtitleFilePath(ctx, "m:"+cfg.DefaultSubLang)
				if path != "" {
					return path, cfg.DefaultSubLang, nil
				}
			}
		}
		if list, ok := info.AutomaticCaptions[cfg.DefaultSubLang]; ok && len(list) > 0 {
			url := pickSubtitleURL(list)
			if url != "" {
				p.subMu.Lock()
				p.subTracks = append(p.subTracks, yt.Subtitle{Language: "a:" + cfg.DefaultSubLang, URL: url, IsAuto: true})
				p.subMu.Unlock()
				path := p.subtitleFilePath(ctx, "a:"+cfg.DefaultSubLang)
				if path != "" {
					return path, cfg.DefaultSubLang, nil
				}
			}
		}
		log.Printf("[player] default sub lang %s unavailable, falling back to ASR", cfg.DefaultSubLang)
	}

	candidates := asrCandidates(info)
	if len(candidates) == 0 {
		return "", "", fmt.Errorf("no ASR source")
	}
	var lastLang string
	for _, asrLang := range candidates {
		lastLang = asrLang
		if path := p.subtitleFilePath(ctx, "a:"+asrLang); path != "" {
			return path, asrLang, nil
		}
	}
	return "", "", fmt.Errorf("ASR %s unavailable", lastLang)
}

// getTranslationViaTlang fetches the ASR translation by appending &tlang=
// to the original ASR's timedtext base URL. Falls back to yt-dlp if the
// track isn't a timedtext URL.
func (p *PlayerService) getTranslationViaTlang(ctx context.Context, asrTrack *yt.Subtitle, targetLang string) (string, error) {
	baseURL := asrTrack.URL
	if strings.Contains(baseURL, "timedtext") {
		transURL := baseURL + "&tlang=" + targetLang + "&fmt=vtt"
		v, err := yt.DownloadSubtitle(ctx, transURL, p.currentVideoID, p.cookieHeader())
		if err != nil {
			return "", err
		}
		v = strings.TrimSpace(v)
		if v == "" || strings.HasPrefix(v, "#EXTM3U") {
			return "", fmt.Errorf("translation returned M3U8 or empty")
		}
		return p.writeSubtitleFile("t:"+targetLang, v)
	}
	return p.subtitleFilePath(context.Background(), "a:"+targetLang), nil
}

// buildDualSubtitle merges original + translation (same timeline) into
// a stacked .vtt and returns its path, or "" on failure.
func (p *PlayerService) buildDualSubtitle(origPath, transPath, asrLang, targetLang string) string {
	orig, err1 := os.ReadFile(origPath)
	trans, err2 := os.ReadFile(transPath)
	if err1 != nil || err2 != nil {
		return ""
	}
	merged := mergeVttStacked(orig, trans)
	if len(merged) == 0 {
		return ""
	}
	dir := yt.SubtitleDirFor(p.currentVideoID)
	out := filepath.Join(dir, "dual-"+sanitizeFileName(asrLang)+"-"+sanitizeFileName(targetLang)+".vtt")
	if err := os.WriteFile(out, merged, 0o644); err != nil {
		log.Printf("[player] write dual subtitle: %v", err)
		return ""
	}
	log.Printf("[player] built dual subtitle %s + %s -> %s", asrLang, targetLang, filepath.Base(out))
	return out
}

// buildTranslatorDualSubtitle translates the original ASR cues via the free
// web services (Google / Caiyun in parallel, Youdao as backup) and writes a
// stacked .vtt (original on top, translation below).
func (p *PlayerService) buildTranslatorDualSubtitle(ctx context.Context, origPath, asrLang, targetLang string) string {
	orig, err := os.ReadFile(origPath)
	if err != nil {
		log.Printf("[player] read ASR subtitle failed: %v", err)
		return ""
	}
	cues := parseVttCues(orig)
	if len(cues) == 0 {
		return ""
	}
	lines := make([]string, len(cues))
	for i, c := range cues {
		lines[i] = stripVttTags(c.text)
	}
	sourceLang := strings.TrimSuffix(asrLang, "-orig")
	dir := yt.SubtitleDirFor(p.currentVideoID)
	cachePath := filepath.Join(dir, "llm-translations.json")
	cache := loadTranslationCache(cachePath)
	langKey := sourceLang + "->" + targetLang
	known := cache[langKey]
	if known == nil {
		known = map[string]string{}
	}

	seen := map[string]bool{}
	pending := make([]string, 0)
	for _, line := range lines {
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		if known[line] == "" {
			pending = append(pending, line)
		}
	}
	if len(pending) > 0 {
		started := time.Now()
		msKey, msEndpoint, msRegion := config.GetMSTranslatorConfig()
		var msCfg translate.MicrosoftConfig
		if msKey != "" && msEndpoint != "" && msRegion != "" {
			msCfg = translate.MicrosoftConfig{
				Key:      msKey,
				Endpoint: msEndpoint,
				Region:   msRegion,
			}
		}
		dlKey, dlEndpoint := config.GetDeepLConfig()
		var dlCfg translate.DeepLConfig
		if dlKey != "" {
			dlCfg = translate.DeepLConfig{
				Key:      dlKey,
				Endpoint: dlEndpoint,
			}
		}
		merged, err := translate.Translate(ctx, sourceLang, targetLang, pending, msCfg, dlCfg)
		if err != nil {
			log.Printf("[player] subtitle translation partial: %v", err)
		}
		// translate.With returns a nil map (not an error-only result) when no
		// service produced any translation; a later DeepL merge writes into
		// this map, so normalize it to avoid a nil-map panic that takes the
		// whole process down (crash.log: "assignment to entry in nil map").
		if merged == nil {
			merged = map[string]string{}
		}
		// Try DeepL as additional fallback if Microsoft also failed
		if dlCfg.IsValid() && len(merged) < len(pending) {
			dlMerged, dlErr := translate.DeepLTranslateForTest(ctx, sourceLang, targetLang, pending, dlCfg)
			if dlErr == nil {
				for line, tr := range dlMerged {
					if _, ok := merged[line]; !ok {
						merged[line] = tr
					}
				}
			}
		}
		for line, tr := range merged {
			known[line] = tr
		}
		cache[langKey] = known
		saveTranslationCache(cachePath, cache)
		log.Printf("[player] translation cache: %d/%d unique lines translated in %s",
			len(known), len(seen), time.Since(started).Round(time.Millisecond))
	}

	translated := make([]string, len(lines))
	for i, line := range lines {
		translated[i] = known[line]
	}

	// 如果目标语言是繁体中文，把简体翻译结果转成繁体。
	if isTraditional(targetLang) {
		for i := range translated {
			if translated[i] != "" {
				translated[i] = translate.SimplifiedToTraditional(translated[i])
			}
		}
	}

	// If not a single line got a translation, this isn't really a dual
	// subtitle (just the original) — signal failure so the caller falls back
	// to the single ASR subtitle instead of showing a fake "dual".
	translatedCount := 0
	for _, t := range translated {
		if t != "" {
			translatedCount++
		}
	}
	if translatedCount == 0 {
		log.Printf("[player] no usable translation into %s; keeping single ASR", targetLang)
		return ""
	}

	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for i, c := range cues {
		b.WriteString(c.time)
		if lines[i] != "" {
			b.WriteString("\n" + lines[i])
		}
		if i < len(translated) && translated[i] != "" && translated[i] != lines[i] {
			b.WriteString("\n" + translated[i])
		}
		b.WriteString("\n\n")
	}
	out := filepath.Join(dir, "dual-"+sanitizeFileName(asrLang)+"-"+sanitizeFileName(targetLang)+"-tr.vtt")
	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		log.Printf("[player] write translator dual subtitle: %v", err)
		return ""
	}
	log.Printf("[player] built translator dual subtitle %s + %s -> %s", asrLang, targetLang, filepath.Base(out))
	return out
}

// subAddDirect adds a subtitle .vtt file directly to the active player.
// Internal: via the embedded mpv object. External: forwarded to the idle mpv
// over IPC (so external mpv also shows the subtitle we downloaded).
func (p *PlayerService) subAddDirect(path string) {
	if p.playbackMode == PlaybackExternalMPV {
		if p.externalIdle && p.ipcConn != nil {
			if err := p.sendIPC("sub-add", path, "select"); err != nil {
				log.Printf("[player] external sub-add %s failed: %v", filepath.Base(path), err)
				return
			}
			log.Printf("[player] external sub-add ok: %s", filepath.Base(path))
		} else {
			log.Printf("[player] external sub-add %s skipped (no idle mpv)", filepath.Base(path))
		}
		return
	}
	m, err := p.ensureMPV()
	if err != nil {
		log.Printf("[player] ensureMPV failed: %v", err)
		return
	}
	if err := p.subAdd(m, path); err != nil {
		log.Printf("[player] sub-add %s failed: %v", path, err)
		return
	}
	log.Printf("[player] sub-add ok: %s", filepath.Base(path))
}

// GetCurrentSubtitle returns the currently active subtitle key ("a:zh-TW",
// "t:en", etc.) or "" when subtitles are off. Used by the UI toggle button.
func (p *PlayerService) GetCurrentSubtitle(ctx context.Context) (string, error) {
	p.subMu.Lock()
	defer p.subMu.Unlock()
	return p.subCur, nil
}

// indexSubtitles registers the subtitle tracks the user can pick (the target
// language sets, limited to those the video actually has) so the chip row can
// list them instantly. Listing is free — the URLs already came with the video
// info. No subtitle bytes are downloaded here; a track is fetched on demand
// when the user picks it, to avoid hammering YouTube (which returns HTTP 429
// when too many timedtext requests are made at once).
func (p *PlayerService) indexSubtitles(ctx context.Context, info *yt.VideoInfo) {
	p.subMu.Lock()
	p.subText = make(map[string]string)
	p.subFiles = make(map[string]string)
	p.subFetchCh = make(map[string]chan struct{})
	p.subCur = ""
	p.subTracks = subtitleTracksFor(info)
	p.subMu.Unlock()

	if len(p.subTracks) == 0 {
		log.Printf("[player] no subtitle tracks for %s", info.ID)
		return
	}
	log.Printf("[player] indexed %d subtitle tracks for %s (fetched on selection)", len(p.subTracks), info.ID)
}

// subtitleTracksFor builds the pickable track list. The ASR source language
// (the reliable auto-generated one) comes first, then the desired manual/auto
// language sets (deduped). Keys are "m:<lang>"/"a:<lang>".
func subtitleTracksFor(info *yt.VideoInfo) []yt.Subtitle {
	seen := map[string]bool{}
	var tracks []yt.Subtitle
	add := func(s yt.Subtitle) {
		if seen[s.Language] {
			return
		}
		seen[s.Language] = true
		tracks = append(tracks, s)
	}

	// 1) ASR source (original) first — the reliable auto-generated caption. The
	//    source is the auto-caption with the FEWEST format variants (the ASR
	//    original has one; auto-translations have many). Using info.Language
	//    directly (e.g. "zh-Hant") often isn't the fetchable key (YouTube may
	//    store it as "zh-TW"), so we detect the real source key instead.
	if srcKey := asrSourceKey(info); srcKey != "" {
		add(yt.Subtitle{Language: "a:" + srcKey, Name: "原聲 " + subLabel(srcKey), URL: pickSubtitleURL(info.AutomaticCaptions[srcKey]), IsAuto: true})
	} else if m := info.Subtitles[info.Language]; len(m) > 0 && info.Language != "" {
		add(yt.Subtitle{Language: "m:" + info.Language, Name: "原聲 " + subLabel(info.Language), URL: pickSubtitleURL(m), IsAuto: false})
	}

	// 2) desired manual + auto sets (deduped against the source).
	for _, lang := range manualSubLangs {
		if list, ok := info.Subtitles[lang]; ok && len(list) > 0 {
			add(yt.Subtitle{Language: "m:" + lang, Name: "手動 " + subLabel(lang), URL: pickSubtitleURL(list), IsAuto: false})
		}
	}
	for _, lang := range autoSubLangs {
		if list, ok := info.AutomaticCaptions[lang]; ok && len(list) > 0 {
			add(yt.Subtitle{Language: "a:" + lang, Name: "自動 " + subLabel(lang), URL: pickSubtitleURL(list), IsAuto: true})
		}
	}

	manualKeys, autoKeys := mapKeys(info.Subtitles), mapKeys(info.AutomaticCaptions)

	// 3) Nothing in the configured languages? Fall back to whatever manual /
	//    auto captions the video actually offers (capped) so the selector row
	//    is not silently empty for videos whose captions live in other langs.
	if len(tracks) == 0 {
		for _, k := range manualKeys {
			if len(tracks) >= 6 {
				break
			}
			if list, ok := info.Subtitles[k]; ok && len(list) > 0 {
				add(yt.Subtitle{Language: "m:" + k, Name: "手動 " + subLabel(k), URL: pickSubtitleURL(list), IsAuto: false})
			}
		}
		for _, k := range autoKeys {
			if len(tracks) >= 6 {
				break
			}
			if list, ok := info.AutomaticCaptions[k]; ok && len(list) > 0 {
				add(yt.Subtitle{Language: "a:" + k, Name: "自動 " + subLabel(k), URL: pickSubtitleURL(list), IsAuto: true})
			}
		}
	}

	first := ""
	if len(tracks) > 0 {
		first = tracks[0].Language
	}
	log.Printf("[subtitles] video=%s source=%q manual=%d auto=%d -> %d track(s), first=%s",
		info.ID, info.Language, len(manualKeys), len(autoKeys), len(tracks), first)
	return tracks
}

// subLabel returns a friendly name for a language code, falling back to the code.
func subLabel(code string) string {
	if n, ok := subLangNames[code]; ok {
		return n
	}
	return code
}

// asrCandidates returns auto-caption keys in priority order. The video's
// source language comes first: YouTube stores the original ASR as "<source>-orig"
// (or just "<source>"), while translations get their own language keys. This
// avoids picking a random translation (e.g. "ko") for a Japanese video.
func asrCandidates(info *yt.VideoInfo) []string {
	var out []string
	seen := map[string]bool{}
	add := func(k string) {
		if k == "" || seen[k] || len(info.AutomaticCaptions[k]) == 0 {
			return
		}
		seen[k] = true
		out = append(out, k)
	}

	src := strings.TrimSpace(info.Language)
	normalized := strings.ToLower(strings.ReplaceAll(src, "_", "-"))
	add(src + "-orig")
	add(normalized + "-orig")
	add(src)
	add(normalized)
	if i := strings.IndexByte(normalized, '-'); i > 0 {
		base := normalized[:i]
		add(base + "-orig")
		add(base)
	}

	// Deterministic fallback: fewest format variants first (the original usually
	// has one), prefer "-orig" keys, then sort by name so map order cannot
	// make two calls pick different languages for the same video.
	keys := mapKeys(info.AutomaticCaptions)
	sort.SliceStable(keys, func(i, j int) bool {
		ni, nj := len(info.AutomaticCaptions[keys[i]]), len(info.AutomaticCaptions[keys[j]])
		if ni != nj {
			return ni < nj
		}
		oi, oj := strings.HasSuffix(keys[i], "-orig"), strings.HasSuffix(keys[j], "-orig")
		if oi != oj {
			return oi
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		add(k)
	}
	return out
}

func asrSourceKey(info *yt.VideoInfo) string {
	c := asrCandidates(info)
	if len(c) == 0 {
		return ""
	}
	return c[0]
}

func mapKeys(m map[string][]yt.Subtitle) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func pickSubtitleURL(list []yt.Subtitle) string {
	for _, s := range list {
		if strings.Contains(strings.ToLower(s.Ext), "vtt") {
			return s.URL
		}
	}
	if len(list) > 0 {
		return list[0].URL
	}
	return ""
}

func (p *PlayerService) writeSubtitleFile(lang, vtt string) (string, error) {
	dir := yt.SubtitleDirFor(p.currentVideoID)
	path := filepath.Join(dir, "direct-"+sanitizeFileName(lang)+".vtt")
	if err := os.WriteFile(path, []byte(vtt), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// validSubtitleFile reports whether path holds a usable .vtt: non-empty and not
// a stray M3U8 manifest that an earlier buggy path may have saved as a .vtt.
func validSubtitleFile(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return false
	}
	return !strings.HasPrefix(string(b), "#EXTM3U")
}

// cachedSubtitleFile returns a .vtt already on disk for this track (from a
// prior session) so it can be reused instead of re-fetching (which may hit a
// 429). First the deterministic fast-GET cache (direct-<name>.vtt), then any
// yt-dlp output in the video dir whose filename embeds this track's language
// (yt-dlp's exact subtitle filename varies, so match by language substring and
// take the newest valid file).
func (p *PlayerService) cachedSubtitleFile(name string) string {
	dir := yt.SubtitleDirFor(p.currentVideoID)
	if f := filepath.Join(dir, "direct-"+sanitizeFileName(name)+".vtt"); validSubtitleFile(f) {
		return f
	}
	raw := name
	if i := strings.IndexByte(name, ':'); i >= 0 {
		raw = name[i+1:]
	}
	needle := strings.ToLower(raw)
	var best string
	var bestTime time.Time
	for _, f := range globFiles(dir, p.currentVideoID+"*.vtt") {
		if !validSubtitleFile(f) {
			continue
		}
		if !strings.Contains(strings.ToLower(filepath.Base(f)), needle) {
			continue
		}
		if st, err := os.Stat(f); err == nil && st.ModTime().After(bestTime) {
			bestTime = st.ModTime()
			best = f
		}
	}
	return best
}

// globFiles is filepath.Glob (kept as a helper so tests can stub it).
func globFiles(dir, pattern string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, pattern))
	return m
}

// SetSubtitle selects a subtitle track (keyed "m:<lang>" or "a:<lang>") in the
// active player, or turns subtitles off when name is empty. Uses the already
// downloaded file when available, otherwise fetches it on demand. In external
// idle-IPC mode the chosen .vtt is forwarded to the running mpv.
func (p *PlayerService) SetSubtitle(ctx context.Context, name string) error {
	p.subMu.Lock()
	cur := p.subCur
	p.subMu.Unlock()
	log.Printf("[player] SetSubtitle name=%q (cur=%q, mode=%d)", name, cur, p.playbackMode)

	if name == "" {
		p.subMu.Lock()
		p.subCur = ""
		p.subMu.Unlock()
		// Always clear, regardless of cur — a guard that skipped the command
		// when cur=="" left a visible subtitle on.
		p.clearSubtitles()
		log.Printf("[player] subtitle off (cleared)")
		return nil
	}

	// Resolve a usable .vtt path for the requested track.
	path := p.subtitleFilePath(ctx, name)
	if path == "" {
		return fmt.Errorf("字幕 %s 暫無法載入（可能被 YouTube 限流、或此語言無可用字幕），請稍後再試", name)
	}

	// 如果雙字幕已啟用且雙字幕檔已存在，直接載入雙字幕（含原始＋翻譯），
	// 避免只顯示單軌。
	if p.currentVideoID != "" {
		cfg, _ := config.Load()
		if cfg.DualSubtitle && cfg.DualTargetLang != "" {
			rawLang := name
			if i := strings.IndexByte(name, ':'); i >= 0 {
				rawLang = name[i+1:]
			}
			// 雙字幕檔名使用完整的 ASR key（含 -orig），跟 buildTranslatorDualSubtitle 一致。
			dualPath := filepath.Join(
				yt.SubtitleDirFor(p.currentVideoID),
				"dual-"+sanitizeFileName(rawLang)+"-"+sanitizeFileName(cfg.DualTargetLang)+"-tr.vtt",
			)
			if _, err := os.Stat(dualPath); err == nil {
				log.Printf("[player] SetSubtitle %s: reusing dual subtitle %s", name, filepath.Base(dualPath))
				path = dualPath
			}
		}
	}

	switch p.playbackMode {
	case PlaybackInternal:
		m, err := p.ensureMPV()
		if err != nil {
			return err
		}
		if err := p.subAdd(m, path); err != nil {
			log.Printf("[player] sub-add %s failed: %v", name, err)
			return err
		}
		if sub, e2 := m.GetPropertyInt("sub"); e2 == nil {
			log.Printf("[player] sub-add %s ok, path=%s, mpv sub index=%d", name, filepath.Base(path), sub)
		} else {
			log.Printf("[player] sub-add %s ok, path=%s (mpv sub index read: %v)", name, filepath.Base(path), e2)
		}
		p.subMu.Lock()
		p.subCur = name
		p.subMu.Unlock()
	case PlaybackExternalMPV:
		if p.externalIdle && p.ipcConn != nil {
			if err := p.sendIPC("sub-add", path, "select"); err != nil {
				log.Printf("[player] forward subtitle to mpv failed: %v", err)
				return err
			}
			log.Printf("[player] forwarded subtitle to external mpv: %s", filepath.Base(path))
			p.subMu.Lock()
			p.subCur = name
			p.subMu.Unlock()
		} else {
			log.Printf("[player] SetSubtitle %s skipped: external mpv not controllable (idle=%v, ipc=%v)",
				name, p.externalIdle, p.ipcConn != nil)
		}
	}
	return nil
}

// subtitleFilePath returns a local .vtt path for the track. It is deduplicated
// per track: the background prefetch, the auto-enable, and a manual click all
// share one download (via subFetchCh) so a track is never fetched twice. A
// track that cannot be fetched returns "" so the caller can treat it as
// unavailable and dim its button.
func (p *PlayerService) subtitleFilePath(ctx context.Context, name string) string {
	// 1) Already fetched -> instant. Try the exact key first, then with
	// "a:" / "m:" prefixes (auto/manual) since callers may pass the bare
	// language code.
	p.subMu.Lock()
	if path := p.subFiles[name]; path != "" {
		p.subMu.Unlock()
		return path
	}
	if !strings.ContainsRune(name, ':') {
		for _, prefix := range []string{"a:", "m:"} {
			if path := p.subFiles[prefix+name]; path != "" {
				p.subFiles[name] = path // cache under the bare key too
				p.subMu.Unlock()
				return path
			}
		}
	}
	// 2) Someone is already downloading this track -> wait for their result.
	ch, inFlight := p.subFetchCh[name]
	if inFlight {
		p.subMu.Unlock()
		<-ch
		p.subMu.Lock()
		defer p.subMu.Unlock()
		return p.subFiles[name]
	}
	// 3) We are the one who downloads it.
	ch = make(chan struct{})
	p.subFetchCh[name] = ch
	p.subMu.Unlock()
	path := p.downloadSubtitleFile(ctx, name)
	close(ch)
	return path
}


// and caches the path on success. Returns "" when it could not be fetched.
func (p *PlayerService) downloadSubtitleFile(ctx context.Context, name string) string {
	// Reuse a .vtt already on disk from a prior session: no re-fetch, so a
	// subtitle we already have keeps working even when YouTube is 429-ing us
	// now (this is why a previously-downloaded direct-a_ja.vtt should attach
	// without a new request).
	if d := p.cachedSubtitleFile(name); d != "" {
		p.subMu.Lock()
		p.subFiles[name] = d
		p.subMu.Unlock()
		log.Printf("[player] subtitle %s reused from disk: %s", name, d)
		return d
	}
	p.subMu.Lock()
	vtt, haveText := p.subText[name]
	track, okTrack := p.subtitleByName(name)
	p.subMu.Unlock()

	if haveText {
		if w, werr := p.writeSubtitleFile(name, vtt); werr == nil {
			p.subMu.Lock()
			p.subFiles[name] = w
			p.subMu.Unlock()
			return w
		}
	}
	if !okTrack {
		return ""
	}
	rawLang := name
	if i := strings.IndexByte(name, ':'); i >= 0 {
		rawLang = name[i+1:]
	}
	// Fast path: fetch the timedtext URL directly. Short videos return the VTT
	// text; long videos return an HLS (#EXTM3U) split-subtitle manifest, which
	// is not usable — reject it and fall through to yt-dlp, which assembles the
	// segments into a proper .vtt.
	if v, ferr := yt.DownloadSubtitle(ctx, track.URL, p.currentVideoID, p.cookieHeader()); ferr == nil {
		v = strings.TrimSpace(v)
		if v != "" && !strings.HasPrefix(v, "#EXTM3U") {
			if w, werr := p.writeSubtitleFile(name, v); werr == nil {
				p.subMu.Lock()
				p.subFiles[name] = w
				p.subMu.Unlock()
				log.Printf("[player] subtitle %s downloaded (timedtext) -> %s", name, w)
				return w
			}
		} else if strings.HasPrefix(v, "#EXTM3U") {
			log.Printf("[player] subtitle %s is a split M3U8 manifest; using yt-dlp", name)
		}
	}
	if d, derr := yt.DownloadSubtitleFile(ctx, p.currentVideoID, rawLang, track.IsAuto, p.cookieFilePath()); derr == nil {
		p.subMu.Lock()
		p.subFiles[name] = d
		p.subMu.Unlock()
		log.Printf("[player] subtitle %s downloaded (yt-dlp) -> %s", name, d)
		return d
	}
	log.Printf("[player] subtitle %s unavailable", name)
	return ""
}

// cookieFilePath lazily writes the configured YouTube cookies to a Netscape
// file (cached for the process) so subtitle/video yt-dlp calls run logged in
// and hit far fewer HTTP 429s. Returns "" when no cookies are configured.
func (p *PlayerService) cookieFilePath() string {
	p.cookieFileMu.Lock()
	defer p.cookieFileMu.Unlock()
	if p.cookieFileReady {
		return p.cookieFile
	}
	p.cookieFileReady = true
	cfg, _ := config.Load()
	if len(cfg.CookiesAll) > 0 {
		if f, err := yt.CreateTempCookieFile(configCookies(cfg)); err == nil && f != "" {
			p.cookieFile = f
		}
	}
	return p.cookieFile
}

// cookieHeader returns the configured YouTube cookies as a single "k=v; ..."
// header value so the fast subtitle GET can run logged-in (like the browser)
// and hit YouTube's rate limits far less often. Returns "" when no cookies are
// configured.
func (p *PlayerService) cookieHeader() string {
	p.cookieFileMu.Lock()
	defer p.cookieFileMu.Unlock()
	if p.cookieHeaderReady {
		return p.cookieHeaderVal
	}
	p.cookieHeaderReady = true
	cfg, _ := config.Load()
	if len(cfg.CookiesAll) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cfg.CookiesAll))
	for k, v := range cfg.CookiesAll {
		parts = append(parts, k+"="+v)
	}
	p.cookieHeaderVal = strings.Join(parts, "; ")
	return p.cookieHeaderVal
}

func sanitizeFileName(s string) string {
	r := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	return r.Replace(s)
}

func (p *PlayerService) subtitleByName(name string) (yt.Subtitle, bool) {
	for _, t := range p.subTracks {
		if t.Language == name {
			return t, true
		}
	}
	// 補上 a: / m: 前綴再試（自動/手動字幕 track 的 key 帶前綴）
	if !strings.ContainsRune(name, ':') {
		for _, prefix := range []string{"a:", "m:"} {
			for _, t := range p.subTracks {
				if t.Language == prefix+name {
					return t, true
				}
			}
		}
	}
	return yt.Subtitle{}, false
}

func (p *PlayerService) ToggleFullscreen(ctx context.Context) (bool, error) {
	switch p.playbackMode {
	case PlaybackInternal:
		hwnd := findMPVWindow()
		if hwnd == 0 {
			p.embedFollowMu.Lock()
			full := p.mpvFullscreen
			p.embedFollowMu.Unlock()
			return full, nil
		}
		p.embedFollowMu.Lock()
		p.mpvFullscreen = !p.mpvFullscreen
		full := p.mpvFullscreen
		p.embedFollowMu.Unlock()

		if full {
			fullscreenMPVWindow(hwnd, p.mainHWND)
		} else {
			p.embedFollowMu.Lock()
			left, top, w, h := p.currentVideoArea(p.mainHWND, hwnd)
			p.embedFollowMu.Unlock()
			repositionMPVWindow(hwnd, left, top, w, h, false)
		}
		return full, nil
	}
	return false, nil
}

func (p *PlayerService) GetStatus(ctx context.Context) (map[string]any, error) {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv == nil {
			return map[string]any{
				"pause":    true,
				"position": 0.0,
				"duration": 0.0,
				"volume":   100.0,
				"url":      p.currentURL,
			}, nil
		}
		pause, _ := p.mpv.GetPause()
		pos, _ := p.mpv.GetTimePos()
		dur, _ := p.mpv.GetDuration()
		vol, _ := p.mpv.GetVolume()
		p.subMu.Lock()
		curSub := p.subCur
		p.subMu.Unlock()
		return map[string]any{
			"pause":       pause,
			"position":    pos,
			"duration":    dur,
			"volume":      vol,
			"audio_delay": p.audioDelay,
			"subtitle":    curSub,
			"url":         p.currentURL,
		}, nil
	}
	return map[string]any{"url": p.currentURL}, nil
}

func (p *PlayerService) Stop(ctx context.Context) error {
	p.playMu.Lock()
	defer p.playMu.Unlock()
	p.currentURL = ""
	p.streamIdx = 0
	p.streamList = nil
	p.cdAttempts = 0

	p.embedFollowMu.Lock()
	p.embedFollow = false
	p.embedFollowGen++
	p.mpvFullscreen = false
	p.uiPlayerOpen = false
	p.playGen++
	p.embedFollowMu.Unlock()

	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			_ = p.mpv.Command("stop")
		}
		hideMPVWindow()
		time.AfterFunc(300*time.Millisecond, hideMPVWindow)
	case PlaybackExternalMPV:
		p.shutdownExternal()
	case PlaybackNative:
		// Native uses the DOM <video>; ensure the native mpv window (if any
		// leftover from an internal-mode session) is fully destroyed so it
		// never lingers on screen behind/over the Native surface.
		p.destroyMPVLocked()
	}
	return nil
}

func (p *PlayerService) ReturnToOriginPage(ctx context.Context) error {
	return nil
}

func (p *PlayerService) GetOriginPage() string {
	return p.originPage
}

func (p *PlayerService) GetPlaybackMode(ctx context.Context) (string, error) {
	switch p.playbackMode {
	case PlaybackExternalMPV:
		return "mpv", nil
	case PlaybackNative:
		return "native", nil
	default:
		return "internal", nil
	}
}

type CurrentStreamURLs struct {
	VideoURL      string  `json:"video_url"`
	AudioURL      string  `json:"audio_url"`
	IsDASH        bool    `json:"is_dash"`
	VideoCodec    string  `json:"video_codec"`
	AudioCodec    string  `json:"audio_codec"`
	VideoMimeType string  `json:"video_mime"`
	AudioMimeType string  `json:"audio_mime"`
	Duration      float64 `json:"duration"`
	Title         string  `json:"title"`
}

func (p *PlayerService) GetCurrentStreamURLs(ctx context.Context) (*CurrentStreamURLs, error) {
	p.playMu.Lock()
	defer p.playMu.Unlock()
	if p.streamIdx >= len(p.streamList) || p.streamIdx < 0 {
		return nil, fmt.Errorf("no current stream")
	}
	s := p.streamList[p.streamIdx]
	// Pass the codec descriptor through verbatim (e.g. "avc1.640028",
	// "vp09...", "av01...", "opus"); the front end writes it straight into
	// the DASH MPD. Only the container mime is derived here.
	vc := strings.ToLower(s.VideoCodec)
	am := "audio/mp4"
	an := strings.ToLower(s.AudioCodec)
	if strings.Contains(an, "opus") || strings.Contains(an, "vorbis") || an == "webm" {
		am = "audio/webm"
	}
	vm := "video/mp4"
	if strings.HasPrefix(vc, "vp") || strings.Contains(vc, "av01") || strings.Contains(vc, "av1") || vc == "webm" {
		vm = "video/webm"
	}
	return &CurrentStreamURLs{
		VideoURL:      s.VideoURL,
		AudioURL:      s.AudioURL,
		IsDASH:        s.IsDASH,
		VideoCodec:    s.VideoCodec,
		AudioCodec:    s.AudioCodec,
		VideoMimeType: vm,
		AudioMimeType: am,
		Duration:      s.Duration,
		Title:         s.Title,
	}, nil
}

// OpenNativePage navigates the whole WebView to the dedicated Native player
// page (option 1: a separate carrier, not the in-page DOM video). The
// embedded libmpv surface is never opened in this mode; the main UI is left
// and the video plays in /ui/native.html.
func (p *PlayerService) OpenNativePage(ctx context.Context, videoID string) error {
	if p.page == nil {
		return fmt.Errorf("web page not ready")
	}
	// Make sure any lingering native mpv window is gone so it can't cover
	// or fight the Native surface.
	p.destroyMPV()
	return p.page.LoadURL("/ui/native.html?id=" + url.QueryEscape(videoID))
}

// CloseNativePage navigates back to the main UI from the dedicated Native page.
func (p *PlayerService) CloseNativePage(ctx context.Context) error {
	if p.page == nil {
		return fmt.Errorf("web page not ready")
	}
	return p.page.LoadURL("/ui/index.html")
}

// LogNative appends a front-end diagnostic line to native.log. The WebView has
// no visible console, so this is how we surface the generated MPD, stream
// URLs, codecs, and Native error details for post-mortem.
func (p *PlayerService) LogNative(ctx context.Context, msg string) error {
	Logf("native.log", "%s", msg)
	return nil
}

var (
	sysFontsMu    sync.Mutex
	sysFontsCache []string
)

// GetSystemFonts returns the family names of fonts installed on this machine
// (from the Windows Fonts folder), for a Word-like font picker. Cached after
// the first read.
func (p *PlayerService) GetSystemFonts(ctx context.Context) ([]string, error) {
	sysFontsMu.Lock()
	if sysFontsCache != nil {
		sysFontsMu.Unlock()
		return sysFontsCache, nil
	}
	sysFontsMu.Unlock()

	// Prefer the OS's localized font-family names (Word/Excel-style, e.g.
	// 新細明體 / 微軟正黑體) via DirectWrite; fall back to scanning the Fonts
	// folder by file name when that yields nothing.
	out := directWriteFonts()
	if len(out) == 0 {
		out = enumerateFontFiles()
	}
	sysFontsMu.Lock()
	sysFontsCache = out
	sysFontsMu.Unlock()
	return out, nil
}

// enumerateFontFiles lists font family names by scanning the Windows Fonts
// folder file names — the non-localized fallback when DirectWrite is
// unavailable.
func enumerateFontFiles() []string {
	var dirs []string
	if w := os.Getenv("WINDIR"); w != "" {
		dirs = []string{filepath.Join(w, "Fonts")}
	} else {
		dirs = []string{`C:\Windows\Fonts`, `/usr/share/fonts`}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
				continue
			}
			name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			name = strings.ReplaceAll(name, "_", " ")
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// mediaMime picks the DASH container mime type from a codec descriptor.
func mediaMime(codec string, isVideo bool) string {
	n := strings.ToLower(codec)
	if isVideo {
		if strings.HasPrefix(n, "vp") || strings.Contains(n, "av01") || strings.Contains(n, "av1") || n == "webm" {
			return "video/webm"
		}
		return "video/mp4"
	}
	if strings.Contains(n, "opus") || strings.Contains(n, "vorbis") || n == "webm" {
		return "audio/webm"
	}
	return "audio/mp4"
}

// NativeMediaURLs are same-origin media-proxy URLs for the dedicated Native
// page, plus the codec/mime/duration the front end writes into its virtual
// MPD. The proxy (mygo://localhost/media/stream/N) streams the current
// stream's video/audio from YouTube with Range support, so Native's DASH
// fetches stay same-origin and never hit googlevideo's CORS wall.
type NativeMediaURLs struct {
	VideoURL   string  `json:"video_url"`
	AudioURL   string  `json:"audio_url"`
	VideoCodec string  `json:"video_codec"`
	AudioCodec string  `json:"audio_codec"`
	VideoMime  string  `json:"video_mime"`
	AudioMime  string  `json:"audio_mime"`
	Duration   float64 `json:"duration"`
	Title      string  `json:"title"`
}

// GetNativeMediaURLs returns the same-origin proxy URLs (mygo://localhost/
// media/stream/{1,2}) for the current stream, plus the metadata Native needs
// to build a valid MPD. Call after Play has resolved the stream list.
func (p *PlayerService) GetNativeMediaURLs(ctx context.Context) (*NativeMediaURLs, error) {
	p.playMu.Lock()
	defer p.playMu.Unlock()
	if p.streamIdx < 0 || p.streamIdx >= len(p.streamList) {
		return nil, fmt.Errorf("no current stream")
	}
	s := p.streamList[p.streamIdx]
	const base = "mygo://localhost"
	au := ""
	if s.AudioURL != "" {
		au = base + "/media/stream/2"
	}
	return &NativeMediaURLs{
		VideoURL:   base + "/media/stream/1",
		AudioURL:   au,
		VideoCodec: s.VideoCodec,
		AudioCodec: s.AudioCodec,
		VideoMime:  mediaMime(s.VideoCodec, true),
		AudioMime:  mediaMime(s.AudioCodec, false),
		Duration:   s.Duration,
		Title:      s.Title,
	}, nil
}

// GetSubtitleVTT returns the WebVTT text for a subtitle track (identified by
// its Language key, e.g. "a:en" / "m:zh-Hant" as returned by ListSubtitles).
// It downloads/caches the file on demand (deduped via subFetchCh) so the
// dedicated web player can build a same-origin <track> blob URL. Returns ""
// when the track cannot be fetched.
func (p *PlayerService) GetSubtitleVTT(ctx context.Context, name string) (string, error) {
	p.subMu.Lock()
	track, ok := p.subtitleByName(name)
	p.subMu.Unlock()
	if !ok {
		return "", fmt.Errorf("unknown subtitle %q", name)
	}
	path := p.subtitleFilePath(ctx, track.Language)
	if path == "" {
		return "", fmt.Errorf("subtitle %q not available", name)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read subtitle: %w", err)
	}
	return string(b), nil
}

// buildDualVTTText returns the merged dual-subtitle WebVTT text for info:
// the ASR original stacked two lines with a translation into
// cfg.DualTargetLang (LLM/MS/DeepL translator preferred, tlang fallback) —
// the same stacked result the internal mpv player builds. It returns "" when
// a translation into the target language cannot be produced.
func (p *PlayerService) buildDualVTTText(ctx context.Context, info *yt.VideoInfo) string {
	cfg, _ := config.Load()
	targetLang := cfg.DualTargetLang
	if targetLang == "" {
		targetLang = "en"
	}
	origPath, asrLang, err := p.getASRSource(ctx, info)
	if err != nil {
		log.Printf("[player] dual: %v", err)
		return ""
	}
	if sameLanguage(targetLang, asrLang) {
		return ""
	}
	// Preferred: translator (LLM/Microsoft/DeepL) merged file.
	if path := p.buildTranslatorDualSubtitle(ctx, origPath, asrLang, targetLang); path != "" {
		if b, rerr := os.ReadFile(path); rerr == nil {
			return string(b)
		}
	}
	// Fallback: YouTube's own &tlang= translation, merged.
	var asrTrack *yt.Subtitle
	if list := info.AutomaticCaptions[asrLang]; list != nil {
		for i := range list {
			if strings.Contains(strings.ToLower(list[i].Ext), "vtt") {
				asrTrack = &list[i]
				break
			}
		}
	}
	if asrTrack != nil {
		if transPath, terr := p.getTranslationViaTlang(ctx, asrTrack, targetLang); terr == nil {
			if merged := p.buildDualSubtitle(origPath, transPath, asrLang, targetLang); merged != "" {
				if b, rerr := os.ReadFile(merged); rerr == nil {
					return string(b)
				}
			}
		}
	}
	return ""
}

// GetDualSubtitleVTT returns the merged dual (original + translation stacked
// on two lines) WebVTT text for the current video, or "" when a translation
// into the target language is unavailable so the front end stays on a single
// track. Used by the native player's "dual subtitle" option.
func (p *PlayerService) GetDualSubtitleVTT(ctx context.Context) (string, error) {
	p.playMu.Lock()
	info := p.currentInfo
	p.playMu.Unlock()
	if info == nil {
		return "", fmt.Errorf("no current video")
	}
	return p.buildDualVTTText(ctx, info), nil
}

// AppSchemeHandler returns an http.Handler that serves the whole mygo://
// scheme: the embedded front-end FS for static assets, and a same-origin
// media proxy under /media/stream/ that streams the current stream's
// video/audio from YouTube with Range support (so Native's DASH segment
// fetches don't get CORS-blocked by googlevideo). Registered via
// mygo.Protocol.Handle("mygo", h).
func (p *PlayerService) AppSchemeHandler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(path, "media/") {
			p.serveMediaStream(w, r, path)
			return
		}
		p.serveStatic(w, r, fsys, path)
	})
}

// serveStatic serves the embedded front-end files. http.ServeContent gives
// us correct Content-Type (by extension) and Range support for free.
func (p *PlayerService) serveStatic(w http.ResponseWriter, r *http.Request, fsys fs.FS, path string) {
	path = strings.Trim(path, "/")
	if f, err := fsys.Open(path); err == nil {
		defer f.Close()
		if rs, ok := f.(io.ReadSeeker); ok {
			http.ServeContent(w, r, path, time.Time{}, rs)
			return
		}
		io.Copy(w, f)
		return
	}
	// SPA fallback: an unknown extension-less route serves the index page.
	if !strings.Contains(path, ".") {
		if idx, err := fsys.Open("ui/index.html"); err == nil {
			defer idx.Close()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.Copy(w, idx)
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

// serveMediaStream proxies the current stream's video (index 1) or audio
// (index 2) from YouTube, honoring the requested Range header, and replies
// with the upstream status (200/206) + Content-Range/Length/Type so Native
// can stream the media same-origin.
func (p *PlayerService) serveMediaStream(w http.ResponseWriter, r *http.Request, path string) {
	// path is "media/stream/1" or "media/stream/2"
	parts := strings.Split(strings.TrimPrefix(path, "media/"), "/")
	var kind string
	if len(parts) >= 2 && parts[0] == "stream" {
		kind = parts[1]
	}
	p.playMu.Lock()
	var target, mime string
	if p.streamIdx >= 0 && p.streamIdx < len(p.streamList) {
		s := p.streamList[p.streamIdx]
		switch kind {
		case "1":
			target, mime = s.VideoURL, mediaMime(s.VideoCodec, true)
		case "2":
			target, mime = s.AudioURL, mediaMime(s.AudioCodec, false)
		}
	}
	p.playMu.Unlock()
	if target == "" {
		Logf("native.log", "PROXY /media/stream/%s -> 404 (no stream loaded)", kind)
		http.Error(w, "no media stream", http.StatusNotFound)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		http.Error(w, "bad upstream url: "+err.Error(), http.StatusBadGateway)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", youtubeReferer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		Logf("native.log", "PROXY /media/stream/%s upstream ERR: %v", kind, err)
		http.Error(w, "upstream fetch failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	Logf("native.log", "PROXY /media/stream/%s -> %d range=%q ct=%s", kind, resp.StatusCode, r.Header.Get("Range"), mime)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (p *PlayerService) SetPlaybackModeString(ctx context.Context, mode string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.PlaybackMode = mode
	if err := cfg.Save(); err != nil {
		return err
	}
	p.playbackMode = parsePlaybackMode(mode)
	return nil
}

func (p *PlayerService) GetVideoInfo(ctx context.Context, videoID string) (*yt.VideoInfo, error) {
	return yt.GetVideoInfo(ctx, videoID, nil)
}

func (p *PlayerService) GetPlayURL(ctx context.Context, videoID string, cid int64) (*yt.VideoInfo, error) {
	cfg, _ := config.Load()
	return yt.GetVideoInfo(ctx, videoID, configCookies(cfg))
}

func (p *PlayerService) SelectStream(ctx context.Context, data *yt.VideoInfo) (*yt.SelectedStream, error) {
	cfg, _ := config.Load()
	return yt.SelectStream(data, cfg.PreferQuality, cfg.PreferCodec)
}

func (p *PlayerService) AddWatchHistory(ctx context.Context, item storage.WatchHistoryItem) error {
	return storage.AddWatchHistory(item)
}

func (p *PlayerService) Close() {
	if p.mpv != nil {
		p.mpv.Destroy()
	}
	p.shutdownExternal()
}

func FindPlayerExecutable(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}

	candidates := []string{}
	if pfiles := os.Getenv("ProgramFiles"); pfiles != "" {
		candidates = append(candidates, filepath.Join(pfiles, name, name+".exe"))
	}
	if pfiles86 := os.Getenv("ProgramFiles(x86)"); pfiles86 != "" {
		candidates = append(candidates, filepath.Join(pfiles86, name, name+".exe"))
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, name, name+".exe"))
	}

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not found", name)
}

func ValidatePlayerPath(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("player not found: %s", path)
	}
	if filepath.Ext(path) != ".exe" {
		return fmt.Errorf("not an executable: %s", path)
	}
	return nil
}