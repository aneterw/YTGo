package yt

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ytgo/internal/xproc"
)

// In-memory cache of extracted video info, keyed by video ID. Replaying the
// same video (or re-entering its channel page) returns in ~0ms instead of
// paying the full yt-dlp spawn + fetch cost again. The stream URLs yt-dlp
// returns stay valid for hours, so a few minutes of caching is safe.
var (
	infoCacheMu sync.Mutex
	infoCache   = make(map[string]*cachedVideoInfo)
)

type cachedVideoInfo struct {
	at   time.Time
	info *VideoInfo
}

const infoCacheTTL = 5 * time.Minute

// ytdlpCacheDir is a persistent yt-dlp cache so its HTTP responses and
// signature lookups survive across runs, speeding up repeated fetches.
func ytdlpCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	cacheDir := filepath.Join(dir, "YTGo", "ytdlp")
	_ = os.MkdirAll(cacheDir, 0755)
	return cacheDir
}

type VideoInfo struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Duration      float64         `json:"duration"`
	IsLive        bool            `json:"is_live"`
	Language      string          `json:"language"` // source audio lang (ASR auto-caption)
	Thumbnail     string          `json:"thumbnail"`
	ChannelID     string          `json:"channel_id"`
	ChannelName   string          `json:"channel_name"`
	ChannelURL    string          `json:"channel_url"`
	ViewCount     int64           `json:"view_count"`
	LikeCount     int64           `json:"like_count"`
	UploadDate    string          `json:"upload_date"`
	Formats       []Format        `json:"formats"`
	Subtitles     map[string][]Subtitle `json:"subtitles"`
	AutomaticCaptions map[string][]Subtitle `json:"automatic_captions"`
}

type Format struct {
	FormatID      string  `json:"format_id"`
	Ext           string  `json:"ext"`
	Resolution    string  `json:"resolution"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	FPS           float64 `json:"fps"`
	VCodec        string  `json:"vcodec"`
	ACodec        string  `json:"acodec"`
	Bandwidth     float64 `json:"tbr"`
	Filesize      int64   `json:"filesize"`
	URL           string  `json:"url"`
	Protocol      string  `json:"protocol"`
	IsDASH        bool    `json:"-"`
	HasVideo      bool    `json:"-"`
	HasAudio      bool    `json:"-"`
	Language      string  `json:"language"`
	FormatNote    string  `json:"format_note"`
}

type Subtitle struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	Language  string `json:"language"`
	Ext       string `json:"ext"`
	IsAuto    bool   `json:"-"`
}

type SelectedStream struct {
	VideoID       string
	Title         string
	Duration      float64
	VideoURL      string
	AudioURL      string
	VideoBackup   []string
	AudioBackup   []string
	Width         int
	Height        int
	VideoCodec    string
	AudioCodec    string
	VideoBandwidth int
	AudioBandwidth int
	IsDASH        bool
	// AudioFileMerge marks a stream whose separate video+audio must be merged
	// at load time via the "audio-file" option (used for live streams, where
	// a runtime audio-add does not attach a second live source).
	AudioFileMerge bool
	Subtitles     []Subtitle
}

// GetVideoInfo fetches a video's info using the default (web) player client.
func GetVideoInfo(ctx context.Context, videoID string, cookies map[string]string) (*VideoInfo, error) {
	return getVideoInfo(ctx, videoID, cookies, "")
}

// GetVideoInfoClient fetches a video's info using a specific YouTube player
// client. YouTube returns a different — sometimes much larger, and sometimes
// the only audio-bearing — set of formats depending on the requesting client.
// Notably, the default web/PC client can return a video-only list for live
// streams (no sound), while the "android" or "mweb" client returns combined
// video+audio formats. Call this when the default client's result has no
// audio.
func GetVideoInfoClient(ctx context.Context, videoID string, cookies map[string]string, client string) (*VideoInfo, error) {
	return getVideoInfo(ctx, videoID, cookies, client)
}

func getVideoInfo(ctx context.Context, videoID string, cookies map[string]string, client string) (*VideoInfo, error) {
	// Serve from the in-memory cache when fresh (same video, no cookies,
	// default client only — a different client changes the format list).
	if len(cookies) == 0 && client == "" {
		infoCacheMu.Lock()
		if c, ok := infoCache[videoID]; ok && time.Since(c.at) < infoCacheTTL {
			infoCacheMu.Unlock()
			return c.info, nil
		}
		infoCacheMu.Unlock()
	}

	args := []string{
		"--dump-json",
		"--no-download",
		"--no-warnings",
		"--skip-download",
		// Do not verify each format is currently reachable — this skips a
		// network check per stream and is the biggest yt-dlp speedup.
		"--no-check-formats",
	}
	if cacheDir := ytdlpCacheDir(); cacheDir != "" {
		// Persistent cache dir speeds up repeated fetches (HTTP + signatures).
		args = append(args, "--cache-dir", cacheDir)
	}
	if client != "" {
		args = append(args, "--extractor-arg", "youtube:player_client="+client)
	}
	args = append(args, "--", videoID)

	if len(cookies) > 0 {
		cookieFile := writeCookiesToTemp(cookies)
		if cookieFile != "" {
			args = append([]string{"--cookies", cookieFile}, args...)
			defer removeTempFile(cookieFile)
		}
	}

	cmd := ytdlpCmd(ctx, args...)
	xproc.Hide(cmd)
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("yt-dlp 失敗: %s", string(exitErr.Stderr))
		}
		return nil, err
	}

	var info VideoInfo
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("解析 yt-dlp 輸出失敗: %w", err)
	}

	classifyFormats(&info)

	// Cache the result (cookie-free, default-client requests only; cookie
	// auth or a non-default client changes the available formats).
	if len(cookies) == 0 && client == "" {
		infoCacheMu.Lock()
		infoCache[videoID] = &cachedVideoInfo{at: time.Now(), info: &info}
		infoCacheMu.Unlock()
	}
	return &info, nil
}

// HasAudio reports whether the format list offers any audio — either a
// dedicated audio-only stream or a combined video+audio (muxed) stream.
func HasAudio(info *VideoInfo) bool {
	for i := range info.Formats {
		if info.Formats[i].HasAudio {
			return true
		}
	}
	return false
}

// StreamURLs is a video (+ optional separate audio) URL pair resolved by
// yt-dlp's format selector. A combined stream has AudioURL empty; a DASH/HLS
// split has both set.
type StreamURLs struct {
	VideoURL string
	AudioURL string
}

// GetStreamURLs asks yt-dlp for the best video-only + best audio-only stream,
// printing URLs via "-g" instead of downloading. This is more reliable than
// reading the raw --dump-json format list for audio: for live streams the
// default web client's dump lists only video, but "ba" still resolves an audio
// rendition. A single call returns either one combined URL (video+audio
// together) or a [video, audio] pair, which the player merges.
//
// maxHeight caps the video resolution (0 = no cap) so playback honours the
// user's preferred quality, e.g. "bestvideo[height<=1080]+bestaudio/best".
func GetStreamURLs(ctx context.Context, videoID string, cookies map[string]string, maxHeight int) (StreamURLs, error) {
	format := "bv+ba/b"
	if maxHeight > 0 {
		format = fmt.Sprintf("bestvideo[height<=%d]+bestaudio/best", maxHeight)
	}
	args := []string{"-f", format, "-g", "--no-warnings", "--no-check-formats"}
	if cacheDir := ytdlpCacheDir(); cacheDir != "" {
		args = append(args, "--cache-dir", cacheDir)
	}
	if len(cookies) > 0 {
		if cookieFile := writeCookiesToTemp(cookies); cookieFile != "" {
			args = append([]string{"--cookies", cookieFile}, args...)
			defer removeTempFile(cookieFile)
		}
	}
	args = append(args, "--", videoID)

	cmd := ytdlpCmd(ctx, args...)
	xproc.Hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return StreamURLs{}, fmt.Errorf("yt-dlp -g 失敗: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return StreamURLs{}, err
	}

	lines := make([]string, 0, 2)
	for _, l := range strings.Split(string(out), "\n") {
		if u := strings.TrimSpace(l); u != "" {
			lines = append(lines, u)
		}
	}
	switch {
	case len(lines) == 0:
		return StreamURLs{}, fmt.Errorf("yt-dlp -g 未回傳 URL")
	case len(lines) == 1:
		// Single file: video and audio are combined in one stream.
		return StreamURLs{VideoURL: lines[0]}, nil
	default:
		// "bv+ba" selection order: best video first, then best audio.
		return StreamURLs{VideoURL: lines[0], AudioURL: lines[1]}, nil
	}
}

func classifyFormats(info *VideoInfo) {
	for i := range info.Formats {
		f := &info.Formats[i]
		f.IsDASH = strings.Contains(f.Protocol, "dash") || strings.Contains(f.Protocol, "m3u8_native")
		f.HasVideo = f.VCodec != "none" && f.VCodec != ""
		f.HasAudio = f.ACodec != "none" && f.ACodec != ""
	}
}

func SelectStream(info *VideoInfo, preferQuality int, preferCodec string) (*SelectedStream, error) {
	var videoFormats, audioFormats []Format

	for i := range info.Formats {
		f := &info.Formats[i]
		if f.HasVideo && !f.HasAudio {
			videoFormats = append(videoFormats, *f)
		} else if f.HasAudio && !f.HasVideo {
			audioFormats = append(audioFormats, *f)
		}
	}

	if len(videoFormats) == 0 {
		for i := range info.Formats {
			f := &info.Formats[i]
			if f.HasVideo {
				videoFormats = append(videoFormats, *f)
			}
		}
	}

	if len(videoFormats) == 0 {
		return nil, fmt.Errorf("無可用影片串流")
	}

	sortFormats(videoFormats, preferQuality, preferCodec)
	sortAudioFormats(audioFormats)
	// Source-language tracks first (winner leading) so the chosen audio and
	// its backup rotation both stay in the video's own language.
	audioFormats = PromoteSourceAudio(audioFormats, info.Language)

	bestVideo := videoFormats[0]
	var bestAudio Format
	if len(audioFormats) > 0 {
		bestAudio = audioFormats[0]
	}

	var videoBackup, audioBackup []string
	for _, v := range videoFormats[1:] {
		videoBackup = append(videoBackup, v.URL)
	}
	for _, a := range audioFormats[1:] {
		audioBackup = append(audioBackup, a.URL)
	}

	subtitles := extractSubtitles(info)

	return &SelectedStream{
		VideoID:         info.ID,
		Title:           info.Title,
		Duration:        info.Duration,
		VideoURL:        bestVideo.URL,
		AudioURL:        bestAudio.URL,
		VideoBackup:     videoBackup,
		AudioBackup:     audioBackup,
		Width:           bestVideo.Width,
		Height:          bestVideo.Height,
		VideoCodec:      bestVideo.VCodec,
		AudioCodec:      bestAudio.ACodec,
		VideoBandwidth:  int(bestVideo.Bandwidth),
		AudioBandwidth:  int(bestAudio.Bandwidth),
		IsDASH:          bestVideo.IsDASH,
		Subtitles:       subtitles,
	}, nil
}

// pickSourceAudio chooses the audio track for a video whose source language is
// sourceLang (the top-level "language" field from yt-dlp, e.g. "ja").
//
// YouTube multi-audio videos expose both the auto-dubbed track (e.g.
// "English (US) …" / "dubbed-auto") and the source track ("Japanese
// original …"), and the highest-bandwidth track is often the dub — so quality
// order alone picks the wrong language (DSvRpiV_m7w: en-US 106.8 kbps beat
// ja 105.9 kbps). Selection order:
//
//  1. formats whose Language matches sourceLang (case-insensitive exact, then
//     prefix so "ja" matches "ja-JP" and "en" matches "en-US")
//  2. among the matches, the one whose format_note contains "original"
//     (YouTube's "(default)" marker is unreliable — it sits on the English
//     dub for some itags, so it is never used)
//  3. otherwise the codec/quality-sorted first entry (unchanged legacy
//     behaviour, also the path for single-audio videos where every track
//     shares one language)
//
// When sourceLang is empty (e.g. live streams) step 1 is skipped but step 2
// still applies, so an untagged-language multi-audio video still gets its
// original track. Formats arrive already sorted by sortAudioFormats.
func pickSourceAudio(formats []Format, sourceLang string) Format {
	return formats[pickSourceAudioIdx(formats, sourceLang)]
}

// pickSourceAudioIdx is pickSourceAudio returning the index into formats.
func pickSourceAudioIdx(formats []Format, sourceLang string) int {
	cand := matchAudioLangIdx(formats, sourceLang)
	if len(cand) == 0 {
		for i := range formats {
			cand = append(cand, i)
		}
	}
	for _, i := range cand {
		if strings.Contains(strings.ToLower(formats[i].FormatNote), "original") {
			return i
		}
	}
	return cand[0]
}

// PromoteSourceAudio returns formats reordered so every source-language track
// precedes every other-language track, with the pickSourceAudio winner first
// among them. Callers that consume formats[0] — buildStreamList's topAudio,
// the audioCandidates probe order, AudioBackup — therefore start at the
// source-language track and, if that track's URL fails its probe, fall back
// one by one through the remaining source-language tracks before ever
// reaching an auto-dub (ja1 → ja2 → … → en). When sourceLang is empty or no
// track matches it, only the legacy single winner (first "original"-noted
// track, else formats[0]) moves to the front. Safe no-op when fewer than two
// formats exist.
func PromoteSourceAudio(formats []Format, sourceLang string) []Format {
	if len(formats) < 2 {
		return formats
	}
	cand := matchAudioLangIdx(formats, sourceLang)
	if len(cand) == 0 {
		pick := pickSourceAudioIdx(formats, sourceLang)
		if pick == 0 {
			return formats
		}
		out := make([]Format, 0, len(formats))
		out = append(out, formats[pick])
		out = append(out, formats[:pick]...)
		out = append(out, formats[pick+1:]...)
		return out
	}
	pick := pickSourceAudioIdx(formats, sourceLang)
	inCand := make([]bool, len(formats))
	for _, i := range cand {
		inCand[i] = true
	}
	out := make([]Format, 0, len(formats))
	out = append(out, formats[pick])
	for _, i := range cand {
		if i != pick {
			out = append(out, formats[i])
		}
	}
	for i := range formats {
		if i != pick && !inCand[i] {
			out = append(out, formats[i])
		}
	}
	return out
}

// matchAudioLangIdx returns the indices of formats whose Language matches lang:
// exact case-insensitive matches win; if none, prefix matches on either side
// (so "ja" matches "ja-JP" and "en" matches "en-US"). Input order is preserved.
func matchAudioLangIdx(formats []Format, lang string) []int {
	if lang == "" {
		return nil
	}
	var exact, prefix []int
	for i, f := range formats {
		if f.Language == "" {
			continue
		}
		if strings.EqualFold(f.Language, lang) {
			exact = append(exact, i)
			continue
		}
		if strings.HasPrefix(f.Language, lang) || strings.HasPrefix(lang, f.Language) {
			prefix = append(prefix, i)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return prefix
}

func sortFormats(formats []Format, preferQuality int, preferCodec string) {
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

		// 畫質優先：越接近 preferQuality 越好
		heightDiffI := abs(fi.Height - preferQuality)
		heightDiffJ := abs(fj.Height - preferQuality)
		if heightDiffI != heightDiffJ {
			return heightDiffI < heightDiffJ
		}

		// 編碼偏好
		ri, rj := codecRank(fi.VCodec), codecRank(fj.VCodec)
		if ri != rj {
			return ri < rj
		}

		// 頻寬越高越好
		return fi.Bandwidth > fj.Bandwidth
	})
}

func sortAudioFormats(formats []Format) {
	sort.SliceStable(formats, func(i, j int) bool {
		fi, fj := formats[i], formats[j]
		// 優先高頻寬、opus > aac > mp4a
		codecPref := func(c string) int {
			cl := strings.ToLower(c)
			if strings.Contains(cl, "opus") { return 0 }
			if strings.Contains(cl, "aac") || strings.Contains(cl, "mp4a") { return 1 }
			return 2
		}
		if codecPref(fi.ACodec) != codecPref(fj.ACodec) {
			return codecPref(fi.ACodec) < codecPref(fj.ACodec)
		}
		return fi.Bandwidth > fj.Bandwidth
	})
}

func extractSubtitles(info *VideoInfo) []Subtitle {
	var subs []Subtitle
	// 手動字幕優先
	for lang, list := range info.Subtitles {
		for _, s := range list {
			subs = append(subs, Subtitle{
				URL:      s.URL,
				Name:     s.Name,
				Language: lang,
				Ext:      s.Ext,
				IsAuto:   false,
			})
		}
	}
	// 自動生成字幕
	for lang, list := range info.AutomaticCaptions {
		for _, s := range list {
			subs = append(subs, Subtitle{
				URL:      s.URL,
				Name:     s.Name + " (自動)",
				Language: lang,
				Ext:      s.Ext,
				IsAuto:   true,
			})
		}
	}
	return subs
}

// DownloadSubtitle fetches a subtitle track's text directly over HTTP and
// normalizes it to WebVTT. It is the fast path used to pre-fetch tracks in
// parallel while the video is still loading, so subtitle selection in the
// internal player is instant. cookieHeader carries the logged-in session
// ("k=v; ...") so the request looks like the browser fetching a subtitle, not
// an anonymous burst (which is what triggers HTTP 429). Pass "" for anonymous.
func DownloadSubtitle(ctx context.Context, subURL, videoID, cookieHeader string) (string, error) {
	u := subURL
	// timedtext endpoints can be forced to return VTT via the fmt= param.
	if strings.Contains(u, "timedtext") && !strings.Contains(u, "fmt=") {
		sep := "&"
		if !strings.Contains(u, "?") {
			sep = "?"
		}
		u = u + sep + "fmt=vtt"
	}
	client := NewClient()
	client.SetHeader("Referer", "https://www.youtube.com/")
	client.SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	if cookieHeader != "" {
		client.SetHeader("Cookie", cookieHeader)
	}
	resp, err := client.R().SetContext(ctx).Get(u)
	if err != nil {
		return "", err
	}
	if resp.StatusCode() != 200 {
		return "", fmt.Errorf("subtitle HTTP %d", resp.StatusCode())
	}
	return string(resp.Body()), nil
}

// DownloadSubtitleFile fetches one subtitle language for a video using a single
// yt-dlp invocation and returns the path of the .vtt it wrote. It is a
// SINGLE attempt: if the language is unavailable (no such subtitle) it errors
// right away so the caller can mark the track unavailable and move on — it does
// not burn ~30s retrying a language that simply does not exist.
func DownloadSubtitleFile(ctx context.Context, videoID, lang string, auto bool, cookiePath string) (string, error) {
	if !IsYTDLPAvailable() {
		return "", fmt.Errorf("yt-dlp 未安裝")
	}
	dir := SubtitleDirFor(videoID)
	args := []string{
		"--skip-download", "--no-warnings", "--quiet",
		"--sub-format", "vtt", "--convert-subs", "vtt",
		"-o", filepath.Join(dir, videoID),
	}
	if cookiePath != "" {
		// Logged-in session: far more tolerant of timedtext rate limits.
		args = append(args, "--cookies", cookiePath)
	}
	if auto {
		args = append(args, "--write-auto-subs")
	} else {
		args = append(args, "--write-subs")
	}
	if lang != "" {
		args = append(args, "--sub-langs", lang)
	}
	if cacheDir := ytdlpCacheDir(); cacheDir != "" {
		args = append(args, "--cache-dir", cacheDir)
	}
	args = append(args, "--", videoID)

	cmd := ytdlpCmd(ctx, args...)
	xproc.Hide(cmd)
	out, runErr := cmd.CombinedOutput()
	// Only trust the "newest" file when yt-dlp actually succeeded; on failure a
	// stale file from another language would otherwise be returned as if this
	// fetch had worked.
	if runErr != nil {
		log.Printf("[Subtitles] fetch %s failed: %v (%s)", lang, runErr, tailLine(string(out)))
		return "", fmt.Errorf("yt-dlp 未產生 %s 的字幕檔 (err: %v)", lang, runErr)
	}
	files, _ := filepath.Glob(filepath.Join(dir, videoID+"*.vtt"))
	sort.Slice(files, func(i, j int) bool {
		si, ei := os.Stat(files[i])
		sj, ej := os.Stat(files[j])
		if ei != nil || ej != nil {
			return filepath.Base(files[i]) < filepath.Base(files[j])
		}
		return si.ModTime().After(sj.ModTime())
	})
	if len(files) > 0 {
		return files[0], nil
	}
	return "", fmt.Errorf("yt-dlp 未產生 %s 的字幕檔", lang)
}

// tailLine returns the last non-empty line of s (for compact failure logs).
func tailLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

// DownloadSubtitleSelection fetches the requested manual subtitle languages
// and the requested auto (auto-caption) languages for a video, in two yt-dlp
// invocations, and returns a map of "m:<lang>" / "a:<lang>" -> local .vtt
// path for whatever actually exists (YouTube has no manual sub for a given
// language, so missing ones simply don't appear). Bundling into two processes
// is far gentler on YouTube than many parallel raw GETs.
func DownloadSubtitleSelection(ctx context.Context, videoID string, manualLangs, autoLangs []string) (map[string]string, error) {
	if !IsYTDLPAvailable() {
		return nil, fmt.Errorf("yt-dlp 未安裝")
	}
	dir, err := os.MkdirTemp("", "ytgo-subsel-*")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	fetch := func(subdir, typePrefix, writeFlag string, langs []string) {
		if len(langs) == 0 {
			return
		}
		sdir := filepath.Join(dir, subdir)
		_ = os.MkdirAll(sdir, 0o755)
		args := []string{
			"--skip-download", "--no-warnings", "--quiet",
			"--convert-subs", "vtt",
			"-o", filepath.Join(sdir, videoID),
			writeFlag,
			"--sub-langs", strings.Join(langs, ","),
		}
		if cacheDir := ytdlpCacheDir(); cacheDir != "" {
			args = append(args, "--cache-dir", cacheDir)
		}
		args = append(args, "--", videoID)
		cmd := ytdlpCmd(ctx, args...)
		xproc.Hide(cmd)
		if err := cmd.Run(); err != nil {
			log.Printf("[Subtitles] yt-dlp %s failed for %s: %v", writeFlag, videoID, err)
		}
		files, _ := filepath.Glob(filepath.Join(sdir, videoID+"*.vtt"))
		prefix := videoID + "-"
		for _, f := range files {
			lang := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), prefix), ".vtt")
			if lang != "" {
				out[typePrefix+":"+lang] = f
			}
		}
		log.Printf("[Subtitles] %s -> %d file(s) for %s", writeFlag, len(files), videoID)
	}
	fetch("m", "m", "--write-subs", manualLangs)
	fetch("a", "a", "--write-auto-subs", autoLangs)
	return out, nil
}

// SubtitlesDir returns a stable, dedicated directory for downloaded subtitle
// .vtt files (organized per video), kept out of the general %TEMP% so the user
// can find and clear them. Created on demand.
func SubtitlesDir() string {
	if base, err := os.UserConfigDir(); err == nil {
		dir := filepath.Join(base, "YTGo", "subtitles")
		if err := os.MkdirAll(dir, 0o755); err == nil {
			return dir
		}
	}
	return os.TempDir()
}

// SubtitleDirFor returns (and creates) the per-video subtitle subdirectory.
func SubtitleDirFor(videoID string) string {
	dir := filepath.Join(SubtitlesDir(), sanitizeVideoID(videoID))
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func sanitizeVideoID(id string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return r.Replace(id)
}

// ClearSubtitles removes all stored subtitle files and returns how many files
// were deleted and how much space (bytes) they occupied.
func ClearSubtitles() (int, int64, error) {
	dir := SubtitlesDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	count, bytes := 0, int64(0)
	for _, e := range entries {
		if e.IsDir() {
			files, _ := filepath.Glob(filepath.Join(dir, e.Name(), "*"))
			count += len(files)
			for _, f := range files {
				if st, err := os.Stat(f); err == nil {
					bytes += st.Size()
				}
			}
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		} else {
			count++
			if st, err := os.Stat(e.Name()); err == nil {
				bytes += st.Size()
			}
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return count, bytes, nil
}

// SubtitleStats reports how many stored subtitle files exist and total bytes.
func SubtitleStats() (int, int64) {
	dir := SubtitlesDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	count, bytes := 0, int64(0)
	for _, e := range entries {
		if e.IsDir() {
			files, _ := filepath.Glob(filepath.Join(dir, e.Name(), "*"))
			count += len(files)
			for _, f := range files {
				if st, err := os.Stat(f); err == nil {
					bytes += st.Size()
				}
			}
		} else {
			count++
			if st, err := os.Stat(filepath.Join(dir, e.Name())); err == nil {
				bytes += st.Size()
			}
		}
	}
	return count, bytes
}

func GetSubtitle(ctx context.Context, subURL string) (string, error) {
	cmd := ytdlpCmd(ctx, "--skip-download", "--write-sub", "--sub-format", "vtt", "--convert-subs", "vtt", "-o", "-", subURL)
	xproc.Hide(cmd)
	output, err := cmd.Output()
	if err != nil {
		// 嘗試直接下載字幕 URL
		return downloadSubtitleDirect(ctx, subURL)
	}
	return string(output), nil
}

func downloadSubtitleDirect(ctx context.Context, url string) (string, error) {
	cmd := exec.CommandContext(ctx, "curl", "-sL", "--max-time", "10", url)
	xproc.Hide(cmd)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func writeCookiesToTemp(cookies map[string]string) string {
	// 簡化：實際應寫入 Netscape 格式 cookie 檔案
	return ""
}

func removeTempFile(path string) {
	cmd := exec.Command("cmd", "/c", "del", path)
	xproc.Hide(cmd)
	_ = cmd.Run()
}

var ytdlpPathMu sync.Mutex
var ytdlpPathResolved string
var safePathOnce sync.Once
var safePathValue string

// safePath returns PATH with entries that cannot be traversed (missing dirs or
// junctions blocked by Windows 11 RedirectionGuard, WinError 448) removed, and
// resolves remaining junctions to their real directories. yt-dlp scans PATH for
// helper programs on startup and aborts with WinError 448 if any entry is an
// untrusted mount point, even when yt-dlp.exe itself lives in the APP dir.
func safePath() string {
	safePathOnce.Do(func() {
		var parts []string
		seen := make(map[string]bool)
		for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
			if entry == "" {
				continue
			}
			real, ok := resolvePath(entry)
			if !ok {
				continue
			}
			key := strings.ToLower(real)
			if seen[key] {
				continue
			}
			seen[key] = true
			parts = append(parts, real)
		}
		safePathValue = strings.Join(parts, string(os.PathListSeparator))
	})
	return safePathValue
}

// resolvePath walks each component of p, replacing junctions/symlinks with
// their real target. filepath.EvalSymlinks does not resolve Windows junctions
// when the traversal is blocked by RedirectionGuard, so Readlink per component
// is needed to eliminate untrusted mount points from the child's PATH.
func resolvePath(p string) (string, bool) {
	vol := filepath.VolumeName(p)
	cur := vol
	if cur != "" && !strings.HasSuffix(cur, string(os.PathSeparator)) {
		cur += string(os.PathSeparator)
	}
	rest := strings.TrimPrefix(filepath.Clean(p), vol)
	for _, part := range strings.Split(rest, string(os.PathSeparator)) {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		for i := 0; i < 8; i++ {
			target, err := os.Readlink(cur)
			if err != nil {
				if _, statErr := os.Stat(cur); statErr != nil {
					return "", false
				}
				break
			}
			if target == "" {
				return "", false
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(cur), target)
			}
			cur = filepath.Clean(target)
		}
	}
	if fi, err := os.Stat(cur); err != nil || !fi.IsDir() {
		return "", false
	}
	return cur, true
}

func cleanYtdlpEnv() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if len(kv) >= 5 && strings.EqualFold(kv[:5], "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "PATH="+safePath())
}

// ytdlpPath resolves a working yt-dlp executable. PATH alone is unreliable:
// a user's PATH can contain an early directory whose yt-dlp shim is broken or
// missing (e.g. a stale scoop mingw bin), so exec.LookPath returns a path that
// fails at exec time with WinError 448. Priority:
//   1. APP directory (yt-dlp.exe shipped with YTGo, user can download it there)
//   2. PATH (standard install — most users just need yt-dlp on PATH)
//   3. Common install locations as fallback
// Each candidate is validated with --version before being adopted.
func ytdlpPath() string {
	ytdlpPathMu.Lock()
	defer ytdlpPathMu.Unlock()
	if ytdlpPathResolved != "" {
		return ytdlpPathResolved
	}

	var candidates []string

	// 1) APP directory: ship yt-dlp.exe alongside ytgo.exe so users are fully
	//    independent of PATH and broken shims.
	if exe, err := os.Executable(); err == nil {
		appDir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(appDir, "yt-dlp.exe"))
	}

	// 2) PATH: standard install, scanned only through traversable directories.
	for _, dir := range filepath.SplitList(safePath()) {
		if dir == "" {
			continue
		}
		for _, name := range []string{"yt-dlp.exe", "yt-dlp.cmd", "yt-dlp.bat"} {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}

	// 3) Common install locations as fallback when PATH resolution returns a
	// broken shim or nothing at all.
	// scoop shims (most common portable install)
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "scoop", "shims", "yt-dlp.exe"))
	}
	// Python user script installs (multiple versions possible)
	for _, py := range []string{"Python311", "Python312", "Python313", "Python314"} {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "Programs", py, "Scripts", "yt-dlp.exe"))
		}
	}

	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(c); os.IsNotExist(err) {
			continue
		}
		if _, ok := runYtdlpVersion(c); ok {
			ytdlpPathResolved = c
			log.Printf("[yt-dlp] resolved executable: %s", c)
			return c
		}
	}

	log.Printf("[yt-dlp] no working yt-dlp executable found; falling back to bare 'yt-dlp'")
	ytdlpPathResolved = "yt-dlp"
	return "yt-dlp"
}

// ResetYtdlpPath clears the cached executable path so a newly downloaded or
// manually installed yt-dlp.exe is picked up without restarting the app.
func ResetYtdlpPath() {
	ytdlpPathMu.Lock()
	ytdlpPathResolved = ""
	ytdlpPathMu.Unlock()
}

func runYtdlpVersion(path string) (string, bool) {
	cmd := exec.Command(path, "--version")
	cmd.Env = cleanYtdlpEnv()
	xproc.Hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// ytdlpCmd builds an exec.Cmd using the resolved yt-dlp executable so every
// invocation uses a validated path rather than PATH-order luck.
func ytdlpCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, ytdlpPath(), args...)
	cmd.Env = cleanYtdlpEnv()
	xproc.Hide(cmd)
	return cmd
}

func IsYTDLPAvailable() bool {
	_, ok := runYtdlpVersion(ytdlpPath())
	return ok
}

func GetYTDLPVersion() string {
	v, ok := runYtdlpVersion(ytdlpPath())
	if !ok {
		return "unknown"
	}
	return v
}

// YtdlpAppDir returns the directory that holds the running YTGo executable, so
// callers can place yt-dlp.exe next to it.
func YtdlpAppDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return ""
}

// YtdlpStatus reports whether a working yt-dlp is available, its resolved path,
// and its version string.
type YtdlpStatus struct {
	Available bool   `json:"available"`
	Path      string `json:"path"`
	Version   string `json:"version"`
	AppDir    string `json:"app_dir"`
}

// GetYtdlpStatus returns the current yt-dlp availability and version.
func GetYtdlpStatus() YtdlpStatus {
	path := ytdlpPath()
	ver, ok := runYtdlpVersion(path)
	if !ok {
		ResetYtdlpPath()
		path = ytdlpPath()
		ver, ok = runYtdlpVersion(path)
	}
	if !ok {
		ver = "unknown"
	}
	return YtdlpStatus{
		Available: ok,
		Path:      path,
		Version:   ver,
		AppDir:    YtdlpAppDir(),
	}
}

// DownloadYtdlp fetches the latest yt-dlp Windows executable from GitHub and
// writes it to dstPath. progress receives bytes received / total.
func DownloadYtdlp(ctx context.Context, dstPath string, progress func(received, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, "GET",
		"https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "YTGo")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub API: HTTP %d", resp.StatusCode)
	}

	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name            string `json:"name"`
			BrowserDownload string `json:"browser_download_url"`
			Size            int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return err
	}

	var assetURL string
	var assetSize int64
	for _, a := range rel.Assets {
		if a.Name == "yt-dlp.exe" {
			assetURL = a.BrowserDownload
			assetSize = a.Size
			break
		}
	}
	if assetURL == "" {
		return fmt.Errorf("release %s has no yt-dlp.exe asset", rel.TagName)
	}

	if err := downloadFile(ctx, assetURL, dstPath, assetSize, progress); err != nil {
		return err
	}
	return nil
}

func downloadFile(ctx context.Context, url, dstPath string, total int64, progress func(received, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "YTGo")

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	dir := filepath.Dir(dstPath)
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".yt-dlp-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	buf := make([]byte, 64*1024)
	var received int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				tmp.Close()
				return werr
			}
			received += int64(n)
			if progress != nil {
				progress(received, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			tmp.Close()
			return rerr
		}
	}
	if total > 0 && received != total {
		tmp.Close()
		return fmt.Errorf("download incomplete: %d/%d bytes", received, total)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	var replaceErr error
	for i := 0; i < 10; i++ {
		replaceErr = os.Rename(tmpPath, dstPath)
		if replaceErr == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("無法取代 %s（檔案正被其他程式使用）: %w", dstPath, replaceErr)
}

func FormatDuration(seconds float64) string {
	total := int(seconds)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func ParseDuration(durationStr string) int {
	durationStr = strings.TrimPrefix(durationStr, "PT")
	var hours, minutes, seconds int
	fmt.Sscanf(durationStr, "%dH%dM%dS", &hours, &minutes, &seconds)
	return hours*3600 + minutes*60 + seconds
}