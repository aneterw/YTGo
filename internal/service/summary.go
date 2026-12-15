package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/llm"
	"ytgo/internal/tts"
	"ytgo/internal/yt"
)

type SummaryService struct{}

type SummaryRequest struct {
	VideoID   string `json:"video_id"`
	Title     string `json:"title"`
	Channel   string `json:"channel"`
	Duration  string `json:"duration"`
	Published string `json:"published"`
	Cover     string `json:"cover"`
}

// SummaryResult is what the UI receives: the markdown body plus metadata so
// the page can show which model produced it and when.
type SummaryResult struct {
	Text        string `json:"text"`
	Model       string `json:"model"`
	GeneratedAt string `json:"generated_at"`
	ElapsedMs   int64  `json:"elapsed_ms"`
	Cached      bool   `json:"cached"`
}

type summaryMeta struct {
	Model       string `json:"model"`
	GeneratedAt string `json:"generated_at"`
	ElapsedMs   int64  `json:"elapsed_ms"`
	// Video info so the last summary can be restored to the page without a
	// second video lookup. Older meta files lack these (zero values).
	Title     string `json:"title"`
	Channel   string `json:"channel"`
	Duration  string `json:"duration"`
	Published string `json:"published"`
	Cover     string `json:"cover"`
}

// LastSummary is the most recently generated/cached AI summary across all
// videos, for restoring the summary page on app start.
type LastSummary struct {
	SummaryResult
	VideoID string `json:"video_id"`
	Title   string `json:"title"`
	Channel string `json:"channel"`
	Duration string `json:"duration"`
	Published string `json:"published"`
	Cover  string `json:"cover"`
}

// defaultSummaryInstruction is used when the user leaves the custom prompt
// empty. It deliberately demands depth so small models still produce rich,
// transcript-grounded content instead of restating the video metadata.
const defaultSummaryInstruction = "請以「字幕逐字稿」為唯一內容來源撰寫一份深入、具體、豐富的影片總結（基本資料只供背景參考，不可只就基本資料發散）。" +
	"使用 Markdown 格式，依序包含以下七個小節（用 ## 標題；每個小節標題必須獨立成一行，前後留空行）：\n" +
	"## 內容結構圖（用 ``` 程式碼區塊呈現影片整體架構的縮排文字樹，每個節點附 1 句簡短說明）\n" +
	"## 一句話總結（一句話點出這部影片最核心的價值）\n" +
	"## 主要訴求（影片想傳達的核心想法，逐層展開說明）\n" +
	"## 創作動機（作者為什麼做這部影片，想解決什麼問題或回應什麼話題）\n" +
	"## 重要內容（條列 6~12 個重點，每點附 1~2 句具體說明；保留關鍵數據、案例與術語，重點句可用「」引用原文）\n" +
	"## 結論（作者最終的立場、結論與態度）\n" +
	"## 對觀眾的啟示（條列 3~5 點對我們的實際幫助或行動建議）\n" +
	"要求：全文約 800~1500 字；「內容結構圖」必須放在 ``` 程式碼區塊內；每個小節都要有具體內容，禁止用空泛形容詞充數；若逐字稿資訊不足，請如實說明，不要臆造；"+
	"全文一律使用繁體中文字（例：「總結」「影片」「結構」，不是「总结」「视频」「结构」），唯獨引用影片原話時保留原文用字。"

// Summarize returns an LLM-generated, structured summary of a video based on
// its subtitles. The result is cached per video (summary.md) so re-opening is
// instant; call ClearSummary to regenerate (e.g. after switching models).
func (SummaryService) Summarize(ctx context.Context, req SummaryRequest) (SummaryResult, error) {
	cfg, err := config.Load()
	if err != nil {
		return SummaryResult{}, err
	}
	llmCfg := llm.Config{BaseURL: cfg.LLMBaseURL, APIKey: cfg.LLMAPITKey, Model: cfg.LLMModel, Thinking: cfg.LLMThinking, Temperature: cfg.LLMTemperatureValue()}
	if !llm.IsConfigured(llmCfg) {
		var missing []string
		if strings.TrimSpace(cfg.LLMBaseURL) == "" {
			missing = append(missing, "Base URL")
		}
		if strings.TrimSpace(cfg.LLMAPITKey) == "" {
			missing = append(missing, "API Key")
		}
		if strings.TrimSpace(cfg.LLMModel) == "" {
			missing = append(missing, "Model")
		}
		return SummaryResult{}, fmt.Errorf("LLM 設定不完整，缺少：%s（到「設定→AI 影片總結」填寫後再儲存）", strings.Join(missing, "、"))
	}
	req.VideoID = strings.TrimSpace(req.VideoID)
	if req.VideoID == "" {
		return SummaryResult{}, fmt.Errorf("缺少影片 ID")
	}
	log.Printf("[summary] %s via %s @ %s", req.VideoID, llmCfg.Model, llmCfg.BaseURL)
	start := time.Now()

	dir := yt.SubtitleDirFor(req.VideoID)
	outPath := filepath.Join(dir, "summary.md")
	metaPath := filepath.Join(dir, "summary.meta.json")
	if data, err := os.ReadFile(outPath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		res := SummaryResult{Text: string(data), Cached: true}
		res.fillFromMeta(metaPath)
		return res, nil
	}

	subPath, err := findSubtitleForSummary(ctx, req.VideoID)
	if err != nil {
		return SummaryResult{}, err
	}
	data, err := os.ReadFile(subPath)
	if err != nil {
		return SummaryResult{}, fmt.Errorf("讀取字幕失敗: %w", err)
	}
	cues := parseVttCues(data)
	if len(cues) == 0 {
		return SummaryResult{}, fmt.Errorf("字幕內容為空")
	}
	var b strings.Builder
	var prev string
	for _, c := range cues {
		line := stripVttTags(c.text)
		if line == "" {
			continue
		}
		// ASR WebVTT 的 rolling captions 會讓同一句話連續重複 2~3 次
		// （一行「已完成」＋一行「逐字滾動」，去掉 <c> 標籤後完全相同）。
		// 只合并「連續」重複，保留相隔很遠的真正重複對話。
		if line == prev {
			continue
		}
		prev = line
		b.WriteString(line)
		b.WriteString("\n")
	}
	transcript := b.String()
	log.Printf("[summary] 字幕清洗: %d cues -> %d 行（去掉連續重複）", len(cues), strings.Count(transcript, "\n"))
	// len() 算的是 bytes；中文一字約 3 bytes。原本 48000 bytes 只約 1.6 萬字，
	// 1 小時影片的逐字稿（清洗去重後約 5 萬 bytes）就會被截斷，導致模型誤以為
	// 字幕在牛肉麵場景就結束。提高到 200000 bytes（約 6.6 萬字，涵蓋數小時影片）。
	const maxTranscript = 200000
	if len(transcript) > maxTranscript {
		transcript = transcript[:maxTranscript] + "\n…（字幕過長，僅截取前面部分，請在總結中說明）"
	}

	meta := strings.TrimSpace(strings.Join(nonEmpty([]string{req.Title, req.Channel, req.Duration, req.Published}), " ・ "))
	langName := summaryLanguageName(cfg.SummaryLang)
	instruction := strings.TrimSpace(cfg.SummaryPrompt)
	if instruction == "" {
		instruction = defaultSummaryInstruction
	} else {
		// Custom prompts control structure, but the configured output
		// language is always enforced.
		instruction += "\n輸出必須使用" + langName + "。"
	}
	prompt := fmt.Sprintf(
		"以下是一檔 YouTube 影片的逐字稿與基本資料。\n\n"+
			"%s\n\n"+
			"影片基本資料（僅供背景參考）：%s\n\n"+
			"字幕逐字稿（內容來源）：\n%s",
		instruction, meta, transcript)

	summary, err := llm.Chat(ctx, llmCfg,
		"You are a professional video content analyst. Reply in "+langName+" using Markdown only.",
		prompt)
	if err != nil {
		return SummaryResult{}, err
	}

	now := time.Now().Local().Format("2006-01-02 15:04")
	elapsed := time.Since(start).Milliseconds()
	_ = os.WriteFile(outPath, []byte(summary+"\n"), 0o644)
	_ = os.WriteFile(metaPath, mustMarshal(summaryMeta{
		Model: llmCfg.Model, GeneratedAt: now, ElapsedMs: elapsed,
		Title: req.Title, Channel: req.Channel, Duration: req.Duration,
		Published: req.Published, Cover: req.Cover,
	}), 0o644)
	return SummaryResult{Text: summary, Model: llmCfg.Model, GeneratedAt: now, ElapsedMs: elapsed}, nil
}

func (r *SummaryResult) fillFromMeta(metaPath string) {
	var m summaryMeta
	if data, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	r.Model = m.Model
	r.GeneratedAt = m.GeneratedAt
}

// ClearSummary removes the cached AI summary for a video so the next
// Summarize call regenerates it (useful after switching to a better model).
// Also clears the TTS audio cache so a re-read synthesizes fresh audio.
func (SummaryService) ClearSummary(ctx context.Context, videoID string) error {
	videoID = strings.TrimSpace(videoID)
	if videoID == "" {
		return fmt.Errorf("缺少影片 ID")
	}
	dir := yt.SubtitleDirFor(videoID)
	for _, f := range []string{"summary.md", "summary.meta.json"} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil && !os.IsNotExist(err) {
			log.Printf("[summary] remove %s: %v", f, err)
		}
	}
	if err := tts.ClearCache(); err != nil {
		log.Printf("[summary] clear tts cache: %v", err)
	}
	return nil
}

// LastSummary returns the most recent cached/generated AI summary across all
// videos (by meta file mtime), or (nil, nil) when there is none. The UI uses
// it to restore the last summary on the 總結 page at app start.
func (SummaryService) LastSummary(ctx context.Context) (*LastSummary, error) {
	root := yt.SubtitlesDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil // no subtitle dir yet — nothing to restore
	}
	var best *LastSummary
	var bestTime time.Time
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		vid := e.Name()
		dir := filepath.Join(root, vid)
		// Directory names are sanitized video ids (normal 11-char ids pass
		// through unchanged).
		mdPath := filepath.Join(dir, "summary.md")
		fi, err := os.Stat(mdPath)
		if err != nil || fi.Size() == 0 {
			continue
		}
		metaPath := filepath.Join(dir, "summary.meta.json")
		mt := fi.ModTime()
		if mfi, err := os.Stat(metaPath); err == nil && mfi.ModTime().After(mt) {
			mt = mfi.ModTime()
		}
		if best != nil && !mt.After(bestTime) {
			continue
		}
		data, err := os.ReadFile(mdPath)
		if err != nil || strings.TrimSpace(string(data)) == "" {
			continue
		}
		res := LastSummary{SummaryResult: SummaryResult{Text: string(data), Cached: true}}
		res.VideoID = vid
		var m summaryMeta
		if mdata, err := os.ReadFile(metaPath); err == nil {
			_ = json.Unmarshal(mdata, &m)
		}
		res.Model = m.Model
		res.GeneratedAt = m.GeneratedAt
		res.ElapsedMs = m.ElapsedMs
		res.Title, res.Channel = m.Title, m.Channel
		res.Duration, res.Published = m.Duration, m.Published
		res.Cover = m.Cover
		best = &res
		bestTime = mt
	}
	return best, nil
}

// EnrichSummary fills the video-info fields of a summary's meta file from the
// YouTube API and returns the enriched LastSummary. Older summaries were
// written without video info, so their hero renders blank until enriched;
// the write-back makes the fix permanent.
func (SummaryService) EnrichSummary(ctx context.Context, videoID string) (*LastSummary, error) {
	videoID = strings.TrimSpace(videoID)
	if videoID == "" {
		return nil, fmt.Errorf("缺少影片 ID")
	}
	cfg, _ := config.Load()
	info, err := yt.GetVideoInfo(ctx, videoID, configCookies(cfg))
	if err != nil {
		return nil, fmt.Errorf("取得影片資料失敗: %w", err)
	}
	dir := yt.SubtitleDirFor(videoID)
	metaPath := filepath.Join(dir, "summary.meta.json")
	var m summaryMeta
	if data, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	if m.Title == "" {
		m.Title = info.Title
	}
	if m.Channel == "" {
		m.Channel = info.ChannelName
	}
	if m.Cover == "" {
		m.Cover = info.Thumbnail
	}
	if m.Published == "" {
		m.Published = info.UploadDate
	}
	if m.Duration == "" && info.Duration > 0 {
		m.Duration = formatSeconds(int64(info.Duration))
	}
	_ = os.WriteFile(metaPath, mustMarshal(m), 0o644)

	last, err := SummaryService{}.LastSummary(ctx)
	if err != nil {
		return nil, err
	}
	if last == nil || last.VideoID != videoID {
		// Return the enriched record for this video even if a newer summary
		// exists elsewhere.
		last = &LastSummary{
			SummaryResult: SummaryResult{Text: readSummaryText(dir), Cached: true},
			VideoID:       videoID,
		}
		last.Model, last.GeneratedAt, last.ElapsedMs = m.Model, m.GeneratedAt, m.ElapsedMs
		last.Title, last.Channel = m.Title, m.Channel
		last.Duration, last.Published, last.Cover = m.Duration, m.Published, m.Cover
	}
	return last, nil
}

func readSummaryText(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "summary.md"))
	if err != nil {
		return ""
	}
	return string(data)
}

// formatSeconds renders seconds as m:ss or h:mm:ss for display chips.
func formatSeconds(total int64) string {
	h, m, s := total/3600, (total%3600)/60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func mustMarshal(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return data
}

// ListModels exposes the model list of an OpenAI-compatible endpoint so the
// settings page can offer a model picker.
func (SummaryService) ListModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	return llm.ListModels(ctx, baseURL, apiKey)
}

// findSubtitleForSummary locates the best available subtitle for a video: the
// ASR original downloaded by the player first, then any cached .vtt, and as a
// last resort fetches the ASR track via the YouTube API + yt-dlp.
func findSubtitleForSummary(ctx context.Context, videoID string) (string, error) {
	dir := yt.SubtitleDirFor(videoID)
	entries, err := os.ReadDir(dir)
	if err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".vtt") {
				continue
			}
			names = append(names, e.Name())
		}
		sort.Strings(names)
		// Prefer the ASR original the player caches (direct-a_*.vtt).
		for _, n := range names {
			if strings.HasPrefix(n, "direct-a_") {
				return filepath.Join(dir, n), nil
			}
		}
		// Then any yt-dlp subtitle dump (e.g. <id>.en-US.vtt), skipping duals.
		for _, n := range names {
			if !strings.HasPrefix(n, "dual-") {
				return filepath.Join(dir, n), nil
			}
		}
	}

	// Nothing cached: fetch the video info and download the ASR original.
	cfg, _ := config.Load()
	cookiePath := (&PlayerService{}).cookieFilePath()
	info, err := yt.GetVideoInfo(ctx, videoID, configCookies(cfg))
	if err == nil {
		candidates := asrCandidates(info)
		if len(candidates) > 0 {
			var lastErr error
			for _, lang := range candidates {
				path, err := yt.DownloadSubtitleFile(ctx, videoID, lang, true, cookiePath)
				if err == nil && path != "" {
					return path, nil
				}
				lastErr = err
			}
			if lastErr != nil {
				return "", fmt.Errorf("下載 ASR 字幕失敗: %w", lastErr)
			}
		}
	} else {
		log.Printf("[summary] get video info for subtitles: %v", err)
	}

	// No ASR track: try manually-uploaded subtitles as a last content source
	// (only a video with literally no subtitles at all should fail here).
	path, err := yt.DownloadSubtitleFile(ctx, videoID, "", false, cookiePath)
	if err == nil && path != "" {
		return path, nil
	}
	return "", fmt.Errorf("這部影片沒有字幕，沒有內容可供 AI 總結")
}

func nonEmpty(vals []string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// summaryLanguageName maps the configured summary language code to the name
// used inside the LLM prompt.
func summaryLanguageName(code string) string {
	switch code {
	case "zh-Hans":
		return "简体中文"
	case "en":
		return "English"
	case "ja":
		return "日本語"
	default:
		return "繁體中文（台灣用語）"
	}
}
