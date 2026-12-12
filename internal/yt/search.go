package yt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"

	"ytgo/internal/xproc"
)

type rawSearchItem struct {
	ID struct {
		VideoID string `json:"videoId"`
	} `json:"id"`
	Snippet struct {
		Title        string `json:"title"`
		ChannelTitle string `json:"channelTitle"`
		ChannelID    string `json:"channelId"`
		Description  string `json:"description"`
		PublishedAt  string `json:"publishedAt"`
		Thumbnails   struct {
			Medium struct {
				URL string `json:"url"`
			} `json:"medium"`
			High struct {
				URL string `json:"url"`
			} `json:"high"`
		} `json:"thumbnails"`
	} `json:"snippet"`
}

type searchResponse struct {
	Items          []rawSearchItem `json:"items"`
	NextPageToken  string          `json:"nextPageToken"`
	PrevPageToken  string          `json:"prevPageToken"`
	PageInfo       struct {
		TotalResults   int `json:"totalResults"`
		ResultsPerPage int `json:"resultsPerPage"`
	} `json:"pageInfo"`
}

func SearchVideos(ctx context.Context, keyword string, page int, pageSize int, apiKey string, pageToken string) (*SearchPage, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("需要 YouTube Data API Key")
	}

	client := NewClient()
	params := map[string]string{
		"part":        "snippet",
		"q":           keyword,
		"type":        "video",
		"maxResults":  strconv.Itoa(pageSize),
		"order":       "relevance",
		"key":         apiKey,
		"safeSearch":  "moderate",
		"videoEmbeddable": "true",
		"videoSyndicated": "true",
	}

	if pageToken != "" {
		params["pageToken"] = pageToken
	}

	u, _ := url.Parse("https://www.googleapis.com/youtube/v3/search")
	q := u.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		resp, err := client.R().SetContext(ctx).Get(u.String())
		if err != nil {
			lastErr = fmt.Errorf("attempt %d: network error: %w", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		var result searchResponse
		if err := parseJSON(resp.Body(), &result); err != nil {
			lastErr = fmt.Errorf("attempt %d: parse error: %w", attempt, err)
			log.Printf("SearchVideos attempt %d parse error: %v", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		if resp.StatusCode() != 200 {
			var errResp struct {
				Error struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
					Errors  []struct {
						Reason string `json:"reason"`
					} `json:"errors"`
				} `json:"error"`
			}
			_ = parseJSON(resp.Body(), &errResp)
			lastErr = fmt.Errorf("API error: %d - %s", errResp.Error.Code, errResp.Error.Message)
			if errResp.Error.Code == 403 {
				for _, e := range errResp.Error.Errors {
					if e.Reason == "quotaExceeded" {
						return nil, fmt.Errorf("API 配額已用盡，請明天再試或使用自己的 API Key")
					}
				}
			}
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		results := toVideoResults(result.Items)
		// search.list omits duration/view/like counts; fetch them with one
		// videos.list call (≤50 IDs, 1 unit) so the tiles can show duration.
		ids := make([]string, 0, len(results))
		for i := range results {
			ids = append(ids, results[i].VideoID)
		}
		if metas := GetVideoMetas(ctx, ids, apiKey); len(metas) > 0 {
			for i := range results {
				if m, ok := metas[results[i].VideoID]; ok {
					results[i].Duration = m.Duration
					results[i].ViewCount = int(m.ViewCount)
					results[i].LikeCount = int(m.LikeCount)
				}
			}
		}
		total := result.PageInfo.TotalResults
		totalPages := (total + pageSize - 1) / pageSize
		if totalPages < 1 {
			totalPages = 1
		}

		return &SearchPage{
			Results:    results,
			Page:       page,
			PageSize:   pageSize,
			Total:      total,
			TotalPages: totalPages,
			NextToken:  result.NextPageToken,
		}, nil
	}

	return nil, fmt.Errorf("search failed after 3 attempts: %w", lastErr)
}

// YTDLPSearch searches YouTube via yt-dlp's "ytsearchN:" extractor. Unlike the
// Data API v3 search it needs no API key and does not consume the daily quota;
// it returns up to `count` results (duration, thumbnail, channel, views).
func YTDLPSearch(ctx context.Context, keyword string, count int) ([]VideoResult, error) {
	if !IsYTDLPAvailable() {
		return nil, fmt.Errorf("yt-dlp 未安裝，無法搜尋")
	}
	if count <= 0 {
		count = 30
	}
	args := []string{
		"--flat-playlist",
		"--dump-json",
		"--no-download",
		"--no-warnings",
		"--ignore-errors",
		fmt.Sprintf("ytsearch%d:%s", count, keyword),
	}
	if cacheDir := ytdlpCacheDir(); cacheDir != "" {
		args = append(args, "--cache-dir", cacheDir)
	}
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	xproc.Hide(cmd)
	output, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && strings.TrimSpace(string(ee.Stderr)) != "" {
			return nil, fmt.Errorf("yt-dlp 搜尋失敗: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("yt-dlp 搜尋: %w", err)
	}
	list := parseYTDLPSearch(output)
	return list, nil
}

func parseYTDLPSearch(output []byte) []VideoResult {
	trimmed := bytes.TrimSpace(output)
	if len(trimmed) == 0 {
		return nil
	}
	// Case 1: a single JSON object with an "entries" array (some yt-dlp builds).
	var wrap struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(trimmed, &wrap); err == nil && len(wrap.Entries) > 0 {
		out := make([]VideoResult, 0, len(wrap.Entries))
		for _, m := range wrap.Entries {
			if m != nil && asString(m["id"]) != "" {
				out = append(out, videoResultFromYTDLP(m))
			}
		}
		return out
	}
	// Case 2: one compact JSON object per line (NDJSON) — yt-dlp's default for
	// multi-result dumps.
	var out []VideoResult
	for _, line := range strings.Split(string(trimmed), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		if asString(m["id"]) != "" {
			out = append(out, videoResultFromYTDLP(m))
		}
	}
	return out
}

func videoResultFromYTDLP(m map[string]any) VideoResult {
	uploader := asString(m["uploader"])
	if uploader == "" {
		uploader = asString(m["channel"])
	}
	thumb := asString(m["thumbnail"])
	if thumb == "" {
		thumb = lastThumbnailURL(m["thumbnails"])
	}
	var dur string
	switch asString(m["live_status"]) {
	case "is_live":
		dur = "直播"
	default:
		if secs := asFloat(m["duration"]); secs > 0 {
			dur = FormatDuration(secs)
		}
	}
	// yt-dlp uses upload_date "YYYYMMDD" or timestamp (unix seconds)
	var pubAt time.Time
	if ts := asFloat(m["timestamp"]); ts > 0 {
		pubAt = time.Unix(int64(ts), 0).UTC()
	} else if d := asString(m["upload_date"]); len(d) == 8 {
		pubAt, _ = time.Parse("20060102", d)
	}

	return VideoResult{
		VideoID:     asString(m["id"]),
		Title:       asString(m["title"]),
		Cover:       thumb,
		ChannelName: uploader,
		ChannelID:   asString(m["channel_id"]),
		Duration:    dur,
		ViewCount:   int(asInt(m["view_count"])),
		LikeCount:   int(asInt(m["like_count"])),
		PublishedAt: pubAt,
		Description: asString(m["description"]),
	}
}

// --- yt-dlp search result cache + in-flight coalescing ---

type ytdlpSearchEntry struct {
	mu       sync.Mutex
	at       time.Time
	list     []VideoResult
	inflight bool
	wg       sync.WaitGroup
}

var (
	ytdlpSearchMu    sync.Mutex
	ytdlpSearchCache = map[string]*ytdlpSearchEntry{}
	ytdlpSearchTTL   = 5 * time.Minute
)

func getSearchEntry(keyword string) *ytdlpSearchEntry {
	ytdlpSearchMu.Lock()
	defer ytdlpSearchMu.Unlock()
	e, ok := ytdlpSearchCache[keyword]
	if !ok {
		e = &ytdlpSearchEntry{}
		ytdlpSearchCache[keyword] = e
	}
	return e
}

// YTDLPSearchCached returns up to `count` results for the keyword, served from
// a short in-memory cache with concurrent fetches coalesced to one per keyword.
func YTDLPSearchCached(ctx context.Context, keyword string, count int) ([]VideoResult, error) {
	for {
		e := getSearchEntry(keyword)
		e.mu.Lock()
		if len(e.list) >= count && time.Since(e.at) < ytdlpSearchTTL {
			out := e.list
			e.mu.Unlock()
			return out, nil
		}
		if !e.inflight {
			e.inflight = true
			e.wg.Add(1)
			e.mu.Unlock()
			list, err := YTDLPSearch(ctx, keyword, count)
			e.mu.Lock()
			if err == nil {
				e.list = list
				e.at = time.Now()
			}
			e.inflight = false
			e.wg.Done()
			e.mu.Unlock()
			return list, err
		}
		e.mu.Unlock()
		e.wg.Wait() // a fetch is in flight; loop to re-check (or re-run if still short)
	}
}

// --- yt-dlp channel video cache + in-flight coalescing ---

type ytdlpChannelEntry struct {
	mu       sync.Mutex
	at       time.Time
	list     []VideoResult
	inflight bool
	wg       sync.WaitGroup
}

var (
	ytdlpChannelMu    sync.Mutex
	ytdlpChannelCache = map[string]*ytdlpChannelEntry{}
	ytdlpChannelTTL   = 5 * time.Minute
)

func getChannelEntry(channelID string) *ytdlpChannelEntry {
	ytdlpChannelMu.Lock()
	defer ytdlpChannelMu.Unlock()
	e, ok := ytdlpChannelCache[channelID]
	if !ok {
		e = &ytdlpChannelEntry{}
		ytdlpChannelCache[channelID] = e
	}
	return e
}

// YTDLPChannel fetches up to `count` videos from a channel using yt-dlp.
func YTDLPChannel(ctx context.Context, channelID string, count int) ([]VideoResult, error) {
	if !IsYTDLPAvailable() {
		return nil, fmt.Errorf("yt-dlp 未安裝，無法搜尋頻道影片")
	}
	if count <= 0 {
		count = 30
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	url := fmt.Sprintf("https://www.youtube.com/channel/%s/videos", channelID)
	args := []string{
		"--flat-playlist",
		"--dump-json",
		"--no-download",
		"--no-warnings",
		"--ignore-errors",
		fmt.Sprintf("--playlist-end=%d", count),
		url,
	}
	if cacheDir := ytdlpCacheDir(); cacheDir != "" {
		args = append(args, "--cache-dir", cacheDir)
	}
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	xproc.Hide(cmd)
	output, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && strings.TrimSpace(string(ee.Stderr)) != "" {
			return nil, fmt.Errorf("yt-dlp 頻道搜尋失敗: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("yt-dlp 頻道搜尋: %w", err)
	}
	list := parseYTDLPSearch(output)
	return list, nil
}

// YTDLPChannelCached returns up to `count` channel videos, served from a short
// in-memory cache with concurrent fetches coalesced to one per channel.
func YTDLPChannelCached(ctx context.Context, channelID string, count int) ([]VideoResult, error) {
	for {
		e := getChannelEntry(channelID)
		e.mu.Lock()
		if len(e.list) >= count && time.Since(e.at) < ytdlpChannelTTL {
			out := e.list
			e.mu.Unlock()
			return out, nil
		}
		if !e.inflight {
			e.inflight = true
			e.wg.Add(1)
			e.mu.Unlock()
			list, err := YTDLPChannel(ctx, channelID, count)
			e.mu.Lock()
			if err == nil {
				e.list = list
				e.at = time.Now()
			}
			e.inflight = false
			e.wg.Done()
			e.mu.Unlock()
			return list, err
		}
		e.mu.Unlock()
		e.wg.Wait()
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}

func asInt(v any) int64 {
	return int64(asFloat(v))
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func lastThumbnailURL(v any) string {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return ""
	}
	last, ok := list[len(list)-1].(map[string]any)
	if !ok {
		return ""
	}
	return asString(last["url"])
}

func toVideoResults(raws []rawSearchItem) []VideoResult {
	out := make([]VideoResult, 0, len(raws))
	for _, r := range raws {
		publishedAt, _ := time.Parse(time.RFC3339, r.Snippet.PublishedAt)
		cover := r.Snippet.Thumbnails.High.URL
		if cover == "" {
			cover = r.Snippet.Thumbnails.Medium.URL
		}

		out = append(out, VideoResult{
			VideoID:     r.ID.VideoID,
			Title:       stripHTML(r.Snippet.Title),
			Cover:       cover,
			ChannelName: r.Snippet.ChannelTitle,
			ChannelID:   r.Snippet.ChannelID,
			Duration:    "",
			ViewCount:   0,
			PublishedAt: publishedAt,
			Description: stripHTML(r.Snippet.Description),
		})
	}
	return out
}

// VideoMeta carries fields the search.list endpoint omits (duration, view and
// like counts, publish date), fetched via a single videos.list call per ≤50 IDs (1 unit).
type VideoMeta struct {
	Duration  string // display form, e.g. "4:56"
	ViewCount int64
	LikeCount int64
	PublishedAt time.Time
}

type rawVideosResponse struct {
	Items []struct {
		Id string `json:"id"`
		Snippet struct {
			PublishedAt string `json:"publishedAt"`
		} `json:"snippet"`
		ContentDetails struct {
			Duration string `json:"duration"`
		} `json:"contentDetails"`
		Statistics struct {
			ViewCount string `json:"viewCount"`
			LikeCount string `json:"likeCount"`
		} `json:"statistics"`
	} `json:"items"`
}

// GetVideoMetas fetches duration + stats for the given video IDs, best-effort.
// Returns a map keyed by video ID; on any API error the partial/empty map is
// returned so the caller can still render results.
func GetVideoMetas(ctx context.Context, videoIDs []string, apiKey string) map[string]VideoMeta {
	out := make(map[string]VideoMeta)
	if len(videoIDs) == 0 || apiKey == "" {
		return out
	}
	client := NewClient()
	for start := 0; start < len(videoIDs); start += 50 {
		end := start + 50
		if end > len(videoIDs) {
			end = len(videoIDs)
		}
		chunk := videoIDs[start:end]
		u, _ := url.Parse("https://www.googleapis.com/youtube/v3/videos")
		q := u.Query()
		q.Set("part", "snippet,contentDetails,statistics")
		q.Set("id", strings.Join(chunk, ","))
		q.Set("key", apiKey)
		u.RawQuery = q.Encode()
		resp, err := client.R().SetContext(ctx).Get(u.String())
		if err != nil || resp.StatusCode() != 200 {
			log.Printf("GetVideoMetas: enrichment call failed (status=%d): %v", resp.StatusCode(), err)
			break
		}
		var vr rawVideosResponse
		if err := parseJSON(resp.Body(), &vr); err != nil {
			break
		}
		for _, it := range vr.Items {
			vid := it.Id
			if vid == "" {
				continue
			}
			pubAt, _ := time.Parse(time.RFC3339, it.Snippet.PublishedAt)
			out[vid] = VideoMeta{
				Duration:    FormatDuration(float64(parseISODurationSeconds(it.ContentDetails.Duration))),
				ViewCount:   parseCount(it.Statistics.ViewCount),
				LikeCount:   parseCount(it.Statistics.LikeCount),
				PublishedAt: pubAt,
			}
		}
	}
	return out
}

// parseCount converts a YouTube Data API string count ("19537887") to int64.
func parseCount(s string) int64 {
	if s == "" {
		return 0
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// parseISODurationSeconds turns "PT1H2M3S" into total seconds.
func parseISODurationSeconds(s string) int {
	rest := strings.TrimPrefix(s, "PT")
	total := 0
	for len(rest) > 0 {
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i == 0 {
			break
		}
		n, _ := strconv.Atoi(rest[:i])
		unit := rest[i]
		rest = rest[i+1:]
		switch unit {
		case 'H':
			total += n * 3600
		case 'M':
			total += n * 60
		case 'S':
			total += n
		}
	}
	return total
}

func stripHTML(s string) string {
	var b strings.Builder
	inTag := false
	for _, c := range s {
		switch {
		case c == '<':
			inTag = true
		case c == '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(c)
			}
		}
}
out := b.String()
for rep, sub := range map[string]string{
	"&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": "\"",
	"&#39;": "'", "&nbsp;": " ",
} {
	out = strings.ReplaceAll(out, rep, sub)
}
return out
}

func NewClient() *resty.Client {
	client := resty.New()
	client.SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	client.SetHeader("Accept", "application/json")
	client.SetTimeout(30 * time.Second)
	return client
}