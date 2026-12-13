// Package translate provides subtitle translation via free web services
// (Google, Caiyun, Youdao) with no API keys, plus optional Microsoft Translator
// (BYOK - Bring Your Own Key). Lines are chunked into 2000-character batches
// joined by newlines, with a 450ms gap between requests, and the workload is
// split across services in parallel.
package translate

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	maxChunkChars = 2000
	requestGap    = 450 * time.Millisecond
	// googleLineGap throttles the per-line fallback requests (used only when a
	// batch comes back re-segmented, so it is not on the common path).
	googleLineGap = 250 * time.Millisecond
	requestTimout = 30 * time.Second
)

// MicrosoftConfig holds Azure Translator credentials (BYOK).
// If zero value, Microsoft Translator is disabled.
type MicrosoftConfig struct {
	Key      string
	Endpoint string
	Region   string
}

func (c MicrosoftConfig) IsValid() bool {
	return c.Key != "" && c.Endpoint != "" && c.Region != ""
}

// DeepLConfig holds DeepL Translator credentials (BYOK).
// If zero value, DeepL Translator is disabled.
type DeepLConfig struct {
	Key      string
	Endpoint string // 可選，預設 api-free.deepl.com
}

func (c DeepLConfig) IsValid() bool {
	return c.Key != ""
}

func (c DeepLConfig) GetEndpoint() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return "https://api-free.deepl.com/v2/translate"
}

// MicrosoftSetupGuide returns setup instructions for users who want to enable Microsoft Translator.
const MicrosoftSetupGuide = `Microsoft Translator (官方 API) — 選用備援服務

這只是免費翻譯服務失效時的最後備援，不填完全不影響基本翻譯功能。

若想啟用 (需自備 Azure 憑證 BYOK)：
1. 註冊 Azure 免費帳號：https://azure.microsoft.com/free/
   - 免費層 F0：每月 200 萬字符，無需信用卡
2. 建立 Translator 資源：搜尋 "Translator" → 選 F0 免費層
3. 取得三個值：
   - KEY 1 (金鑰)
   - 文字端點 (如 https://api.cognitive.microsofttranslator.com/)
   - 區域 (如 southeastasia)
4. 在設定中填入這三個值即可啟用

遇到問題請自行使用 AI 工具 (ChatGPT/Claude/Copilot) 查詢解決。`

type chunk struct {
	lines []string
}

func chunkLines(lines []string) []chunk {
	var chunks []chunk
	cur := chunk{}
	n := 0
	for _, line := range lines {
		if len(cur.lines) > 0 && n+len(line) > maxChunkChars {
			chunks = append(chunks, cur)
			cur = chunk{}
			n = 0
		}
		cur.lines = append(cur.lines, line)
		n += len(line) + 1
	}
	if len(cur.lines) > 0 {
		chunks = append(chunks, cur)
	}
	return chunks
}

var httpClient = &http.Client{Timeout: requestTimout}

func httpPost(ctx context.Context, apiURL string, headers map[string]string, body string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s 回傳 %d: %s", apiURL, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func httpGet(ctx context.Context, apiURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s 回傳 %d: %s", apiURL, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

// --- Google ---------------------------------------------------------------

// GoogleTranslateForTest exports googleTranslate for benchmarking.
func GoogleTranslateForTest(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
	return googleTranslate(ctx, from, to, lines)
}

func googleTranslate(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
	out := make(map[string]string, len(lines))
	for i, chunk := range chunkLines(lines) {
		if i > 0 {
			select {
			case <-time.After(requestGap):
			case <-ctx.Done():
				return out, ctx.Err()
			}
		}
		q := url.QueryEscape(strings.Join(chunk.lines, "\n"))
		u := fmt.Sprintf("https://translate.googleapis.com/translate_a/single?client=gtx&sl=%s&tl=%s&dt=t&q=%s",
			url.QueryEscape(from), url.QueryEscape(to), q)
		data, err := httpGet(ctx, u, map[string]string{"User-Agent": browserUA})
		if err != nil {
			return out, err
		}
		var raw []any
		if err := json.Unmarshal(data, &raw); err != nil {
			return out, fmt.Errorf("Google 回應解析失敗: %w", err)
		}
		if len(raw) == 0 {
			return out, fmt.Errorf("Google 回應為空")
		}
		segments, _ := raw[0].([]any)
		var b strings.Builder
		for _, seg := range segments {
			parts, _ := seg.([]any)
			if len(parts) > 0 {
				if s, ok := parts[0].(string); ok {
					b.WriteString(s)
				}
			}
		}
		got := strings.Split(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n")
		if len(got) == len(chunk.lines) {
			for j, src := range chunk.lines {
				if t := strings.TrimSpace(got[j]); t != "" && t != src {
					out[src] = t
				}
			}
			continue
		}
		// Mismatch: Google translated the whole batch as prose and re-segmented
		// it by its own sentence detection, so segment k no longer maps to input
		// line k. Taking the first N would misalign lines, so best-effort falls
		// back to one request per line (guaranteed 1:1).
		log.Printf("[translate] google batch of %d lines returned %d segments; retranslating line-by-line",
			len(chunk.lines), len(got))
		for _, src := range chunk.lines {
			select {
			case <-time.After(googleLineGap):
			case <-ctx.Done():
				return out, ctx.Err()
			}
			t, err := googleOne(ctx, from, to, src)
			if err != nil {
				continue
			}
			t = strings.TrimSpace(t)
			if t != "" && t != src {
				out[src] = t
			}
		}
	}
	return out, nil
}

// googleOne translates a single line via a dedicated request so the result maps
// 1:1 to the input line (no prose re-segmentation). Used only by the batch
// mismatch fallback.
func googleOne(ctx context.Context, from, to, text string) (string, error) {
	q := url.QueryEscape(text)
	u := fmt.Sprintf("https://translate.googleapis.com/translate_a/single?client=gtx&sl=%s&tl=%s&dt=t&q=%s",
		url.QueryEscape(from), url.QueryEscape(to), q)
	data, err := httpGet(ctx, u, map[string]string{"User-Agent": browserUA})
	if err != nil {
		return "", err
	}
	var raw []any
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("Google 回應解析失敗: %w", err)
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("Google 回應為空")
	}
	segments, _ := raw[0].([]any)
	var b strings.Builder
	for _, seg := range segments {
		parts, _ := seg.([]any)
		if len(parts) > 0 {
			if s, ok := parts[0].(string); ok {
				b.WriteString(s)
			}
		}
	}
	return b.String(), nil
}

// --- Caiyun ---------------------------------------------------------------

// CaiyunTranslateForTest exports caiyunTranslate for benchmarking.
func CaiyunTranslateForTest(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
	return caiyunTranslate(ctx, from, to, lines)
}

const caiyunToken = "token:qgemv4jr1y38jyq6vhvi"

var (
	caiyunMu      sync.Mutex
	caiyunJWT     string
	caiyunBrowser string
)

func caiyunInit(ctx context.Context) error {
	caiyunMu.Lock()
	defer caiyunMu.Unlock()
	if caiyunJWT != "" && caiyunBrowser != "" {
		return nil
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	browser := hex.EncodeToString(b)
	headers := map[string]string{
		"User-Agent":      browserUA,
		"Referer":         "https://fanyi.caiyunapp.com",
		"Origin":          "https://fanyi.caiyunapp.com",
		"Content-Type":    "application/json",
		"app-name":        "xiaoyi",
		"device-id":       browser,
		"os-type":         "web",
		"os-version":      "",
		"version":         "4.6.0",
		"Authorization":   "bearer",
		"X-Authorization": caiyunToken,
	}
	payload, _ := json.Marshal(map[string]string{"browser_id": browser})
	data, err := httpPost(ctx, "https://api.interpreter.caiyunai.com/v1/user/jwt/generate", headers, string(payload))
	if err != nil {
		return err
	}
	var result struct {
		JWT string `json:"jwt"`
	}
	if err := json.Unmarshal(data, &result); err != nil || result.JWT == "" {
		return fmt.Errorf("彩雲 JWT 取得失敗")
	}
	caiyunJWT = result.JWT
	caiyunBrowser = browser
	return nil
}

// caiyunDecrypt mirrors the service's ROT-style cipher over base64 text.
func caiyunDecrypt(cipherText string) (string, error) {
	const normal = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789=.+-_/"
	const cipher = "NOPQRSTUVWXYZABCDEFGHIJKLMnopqrstuvwxyzabcdefghijklm0123456789=.+-_/"
	var b strings.Builder
	for _, r := range cipherText {
		if idx := strings.IndexRune(cipher, r); idx >= 0 {
			b.WriteByte(normal[idx])
		} else {
			b.WriteRune(r)
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(b.String())
	if err != nil {
		return "", err
	}
	return string(decoded), nil
}

func caiyunTranslate(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
	if err := caiyunInit(ctx); err != nil {
		return nil, err
	}
	caiyunMu.Lock()
	browser, jwt := caiyunBrowser, caiyunJWT
	caiyunMu.Unlock()
	headers := map[string]string{
		"User-Agent":      browserUA,
		"Referer":         "https://fanyi.caiyunapp.com",
		"Origin":          "https://fanyi.caiyunapp.com",
		"Content-Type":    "application/json",
		"app-name":        "xiaoyi",
		"device-id":       browser,
		"os-type":         "web",
		"os-version":      "",
		"version":         "4.6.0",
		"Authorization":   "bearer",
		"X-Authorization": caiyunToken,
		"T-Authorization": jwt,
	}
	out := make(map[string]string, len(lines))
	// Caiyun natively accepts a source array, so one request can carry many
	// lines; still cap the payload by characters and keep the request gap.
	for i, chunk := range chunkLines(lines) {
		if i > 0 {
			select {
			case <-time.After(requestGap):
			case <-ctx.Done():
				return out, ctx.Err()
			}
		}
		payload, _ := json.Marshal(map[string]any{
			"browser_id": browser,
			"source":     chunk.lines,
			"trans_type": fmt.Sprintf("%s2%s", from, to),
			"dict":       "true",
			"cached":     "true",
			"replaced":   "true",
			"media":      "text",
			"os_type":    "web",
			"request_id": "web_fanyi",
			"model":      "",
			"style":      "formal",
		})
		data, err := httpPost(ctx, "https://api.interpreter.caiyunai.com/v1/translator", headers, string(payload))
		if err != nil {
			return out, err
		}
		var result struct {
			Target []string `json:"target"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return out, fmt.Errorf("彩雲回應解析失敗: %w", err)
		}
		if len(result.Target) != len(chunk.lines) {
			return out, fmt.Errorf("彩雲行數不符: %d != %d", len(result.Target), len(chunk.lines))
		}
		for j, src := range chunk.lines {
			if t, err := caiyunDecrypt(result.Target[j]); err == nil {
				if t = strings.TrimSpace(t); t != "" && t != src {
					out[src] = t
				}
			}
		}
	}
	return out, nil
}

// --- Microsoft Translator (Official API, BYOK) ------------------------------

// MicrosoftTranslateForTest exports microsoftTranslate for benchmarking.
func MicrosoftTranslateForTest(ctx context.Context, from, to string, lines []string, cfg MicrosoftConfig) (map[string]string, error) {
	return microsoftTranslate(ctx, from, to, lines, cfg)
}

func microsoftTranslate(ctx context.Context, from, to string, lines []string, cfg MicrosoftConfig) (map[string]string, error) {
	if !cfg.IsValid() {
		return nil, fmt.Errorf("Microsoft Translator 未設定憑證")
	}

	headers := map[string]string{
		"Ocp-Apim-Subscription-Key":    cfg.Key,
		"Ocp-Apim-Subscription-Region": cfg.Region,
		"Content-Type":                 "application/json",
	}

	endpoint := strings.TrimSuffix(cfg.Endpoint, "/") + "/translate?api-version=3.0"
	u, _ := url.Parse(endpoint)
	q := u.Query()
	q.Add("from", from)
	q.Add("to", to)
	u.RawQuery = q.Encode()

	out := make(map[string]string, len(lines))
	for i, chunk := range chunkLines(lines) {
		if i > 0 {
			select {
			case <-time.After(requestGap):
			case <-ctx.Done():
				return out, ctx.Err()
			}
		}
		body := []map[string]string{{"Text": strings.Join(chunk.lines, "\n")}}
		b, _ := json.Marshal(body)

		data, err := httpPost(ctx, u.String(), headers, string(b))
		if err != nil {
			return out, err
		}
		var result []map[string]interface{}
		if err := json.Unmarshal(data, &result); err != nil {
			return out, fmt.Errorf("Microsoft Translator 回應解析失敗: %w", err)
		}
		if len(result) == 0 {
			return out, fmt.Errorf("Microsoft Translator 回應為空")
		}

		translations, ok := result[0]["translations"].([]interface{})
		if !ok || len(translations) == 0 {
			return out, fmt.Errorf("Microsoft Translator 回應格式異常")
		}
		got := strings.Split(strings.ReplaceAll(translations[0].(map[string]interface{})["text"].(string), "\r\n", "\n"), "\n")
		if len(got) != len(chunk.lines) {
			return out, fmt.Errorf("Microsoft Translator 行數不符: %d != %d", len(got), len(chunk.lines))
		}
		for j, src := range chunk.lines {
			if t := strings.TrimSpace(got[j]); t != "" && t != src {
				out[src] = t
			}
		}
	}
	return out, nil
}

// --- DeepL Translator (Official API, BYOK) ---------------------------------

// DeepLTranslateForTest exports deepLTranslate for benchmarking.
func DeepLTranslateForTest(ctx context.Context, from, to string, lines []string, cfg DeepLConfig) (map[string]string, error) {
	return deepLTranslate(ctx, from, to, lines, cfg)
}

func deepLTranslate(ctx context.Context, from, to string, lines []string, cfg DeepLConfig) (map[string]string, error) {
	if !cfg.IsValid() {
		return nil, fmt.Errorf("DeepL Translator 未設定憑證")
	}

	headers := map[string]string{
		"Authorization": "DeepL-Auth-Key " + cfg.Key,
		"Content-Type":  "application/json",
	}

	endpoint := cfg.GetEndpoint()

	out := make(map[string]string, len(lines))
	for i, chunk := range chunkLines(lines) {
		if i > 0 {
			select {
			case <-time.After(requestGap):
			case <-ctx.Done():
				return out, ctx.Err()
			}
		}
		// DeepL 支援多行一次請求
		body := map[string]interface{}{
			"text":            chunk.lines,
			"source_lang":     from,
			"target_lang":     to,
			"split_sentences": "nonewlines",
		}
		b, _ := json.Marshal(body)

		data, err := httpPost(ctx, endpoint, headers, string(b))
		if err != nil {
			return out, err
		}
		var result struct {
			Translations []struct {
				Text string `json:"text"`
			} `json:"translations"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return out, fmt.Errorf("DeepL Translator 回應解析失敗: %w", err)
		}
		if len(result.Translations) == 0 {
			return out, fmt.Errorf("DeepL Translator 回應為空")
		}
		if len(result.Translations) != len(chunk.lines) {
			return out, fmt.Errorf("DeepL Translator 行數不符: %d != %d", len(result.Translations), len(chunk.lines))
		}
		for j, src := range chunk.lines {
			if t := strings.TrimSpace(result.Translations[j].Text); t != "" && t != src {
				out[src] = t
			}
		}
	}
	return out, nil
}

// --- Youdao ---------------------------------------------------------------

// YoudaoTranslateForTest exports youdaoTranslate for benchmarking.
func YoudaoTranslateForTest(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
	return youdaoTranslate(ctx, from, to, lines)
}

func youdaoTranslate(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
	headers := map[string]string{
		"User-Agent":       browserUA,
		"Referer":          "https://ai.youdao.com/product-fanyi-text.s",
		"Origin":           "https://ai.youdao.com",
		"Content-Type":     "application/x-www-form-urlencoded; charset=UTF-8",
		"X-Requested-With": "XMLHttpRequest",
	}
	out := make(map[string]string, len(lines))
	for i, chunk := range chunkLines(lines) {
		if i > 0 {
			select {
			case <-time.After(requestGap):
			case <-ctx.Done():
				return out, ctx.Err()
			}
		}
		form := url.Values{"q": {strings.Join(chunk.lines, "\n")}, "from": {from}, "to": {to}}.Encode()
		data, err := httpPost(ctx, "https://aidemo.youdao.com/trans", headers, form)
		if err != nil {
			return out, err
		}
		var result struct {
			Translation []string `json:"translation"`
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return out, fmt.Errorf("有道回應解析失敗: %w", err)
		}
		if len(result.Translation) == 0 {
			return out, fmt.Errorf("有道回應為空")
		}
		got := strings.Split(strings.ReplaceAll(result.Translation[0], "\r\n", "\n"), "\n")
		if len(got) != len(chunk.lines) {
			return out, fmt.Errorf("有道行數不符: %d != %d", len(got), len(chunk.lines))
		}
		for j, src := range chunk.lines {
			if t := strings.TrimSpace(got[j]); t != "" && t != src {
				out[src] = t
			}
		}
	}
	return out, nil
}

// --- Orchestration --------------------------------------------------------

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

type serviceFunc func(ctx context.Context, from, to string, lines []string) (map[string]string, error)

// targetLang maps our display language codes to each service's code.
func targetLang(service, target string) string {
	switch service {
	case "google":
		return mapTarget(target, map[string]string{"zh-Hant": "zh-TW", "zh-TW": "zh-TW"})
	case "caiyun":
		return mapTarget(target, map[string]string{"zh-Hant": "zh-Hant", "zh-TW": "zh-Hant"})
	case "youdao":
		return mapTarget(target, map[string]string{"zh-Hant": "zh-CHT", "zh-TW": "zh-CHT"})
	case "microsoft":
		return mapTarget(target, map[string]string{"zh-Hant": "zh-Hant", "zh-TW": "zh-Hant", "zh": "zh-Hans"})
	case "deepl":
		return mapTarget(target, map[string]string{"zh-Hant": "ZH", "zh-TW": "ZH", "zh": "ZH"})
	}
	return target
}

func mapTarget(target string, mapping map[string]string) string {
	if v, ok := mapping[target]; ok {
		return v
	}
	return target
}

func normalizeSource(lang string) string {
	return strings.TrimSuffix(lang, "-orig")
}

// Translate translates every line into target. The workload is first split
// into two 	shares — Google and Caiyun translate theirs in parallel (2000-char
// batches, 450ms gap). Any lines a service failed to translate are retried
// down the fallback chain (the other parallel service first, then Youdao, then Microsoft Translator, then DeepL if configured).
// Returns a source->translation map.
// microsoftCfg and deepLCfg are optional: pass zero value or omit to disable.
func Translate(ctx context.Context, from, target string, lines []string, microsoftCfg MicrosoftConfig, deeplCfg DeepLConfig) (map[string]string, error) {
	// DeepL: use the caller-provided config; fall back to environment vars if
	// the caller didn't supply a key. This way the app-configured DeepL (BYOK)
	// participates in the main engine and shows up in the [translate] log.
	if deeplCfg.Key == "" {
		deepLKey, deepLEndpoint := GetDeepLConfigFromEnv()
		deeplCfg = DeepLConfig{Key: deepLKey, Endpoint: deepLEndpoint}
	}
	return translateWith(ctx, from, target, lines, googleTranslate, caiyunTranslate, youdaoTranslate, microsoftCfg, deeplCfg)
}

// GetDeepLConfigFromEnv reads DeepL config from environment variables.
// This allows the translate package to work without importing config package.
func GetDeepLConfigFromEnv() (key, endpoint string) {
	return os.Getenv("DEEPL_KEY"), os.Getenv("DEEPL_ENDPOINT")
}

func translateWith(
	ctx context.Context,
	from, target string,
	lines []string,
	google, caiyun, youdao serviceFunc,
	microsoftCfg MicrosoftConfig,
	deepLCfg DeepLConfig,
) (map[string]string, error) {
	unique := make([]string, 0, len(lines))
	seen := map[string]bool{}
	for _, line := range lines {
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		unique = append(unique, line)
	}
	if len(unique) == 0 {
		return map[string]string{}, nil
	}
	from = normalizeSource(from)

	// Build the parallel worker set and how to split lines among them. DeepL
	// joins as a third worker when it's configured, so the ratios are:
	//   DeepL present: 20% Google / 30% DeepL / 50% Caiyun
	//   no DeepL:      1/3 Google / 2/3 Caiyun (unchanged)
	// Google's free endpoint re-segments prose and falls back to slow per-line
	// requests, so it keeps the smallest share; Caiyun is the workhorse.
	deeplOn := deepLCfg.IsValid()
	parallel := []struct {
		name string
		fn   serviceFunc
	}{
		{"google", google},
	}
	if deeplOn {
		parallel = append(parallel, struct {
			name string
			fn   serviceFunc
		}{"deepl", func(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
			return deepLTranslate(ctx, from, to, lines, deepLCfg)
		}})
	}
	parallel = append(parallel, struct {
		name string
		fn   serviceFunc
	}{"caiyun", caiyun})

	shares := make([][]string, len(parallel))
	for i, line := range unique {
		if deeplOn {
			// buckets [google, deepl, caiyun]; i%10: <2 G(20%), <5 D(30%), else C(50%)
			switch i % 10 {
			case 0, 1:
				shares[0] = append(shares[0], line)
			case 2, 3, 4:
				shares[1] = append(shares[1], line)
			default:
				shares[2] = append(shares[2], line)
			}
		} else {
			// buckets [google, caiyun]; i%3==0 G(1/3), else C(2/3)
			if i%3 == 0 {
				shares[0] = append(shares[0], line)
			} else {
				shares[1] = append(shares[1], line)
			}
		}
	}
	results := make([]map[string]string, len(parallel))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	svcErrs := map[string]error{} // per-service last error, for the log
	for i, svc := range parallel {
		if len(shares[i]) == 0 {
			continue
		}
		wg.Add(1)
		go func(i int, name string, fn serviceFunc, part []string) {
			defer wg.Done()
			got, err := fn(ctx, from, targetLang(name, target), part)
			mu.Lock()
			defer mu.Unlock()
			results[i] = got
			if err != nil {
				svcErrs[name] = err
				if firstErr == nil {
					firstErr = err
				}
			}
		}(i, svc.name, svc.fn, shares[i])
	}
	wg.Wait()

	merged := map[string]string{}
	var missing []string
	counts := map[string]int{} // per-service line contribution, for the log
	for i, part := range shares {
		for _, line := range part {
			if t, ok := results[i][line]; ok && t != "" {
				merged[line] = t
				counts[parallel[i].name]++
			} else {
				missing = append(missing, line)
			}
		}
	}

	// Fallback chain for lines the two parallel services failed to translate:
	// try the other parallel service first, then Microsoft Translator, then
	// DeepL (if configured). Youdao is disabled: its endpoints (aidemo/trans,
	// the fanyi SPA webtranslate) are gated behind a dynamic anti-crawler
	// signature, so a cookie alone can't drive them.
	chain := []struct {
		name string
		fn   func(context.Context, string, string, []string) (map[string]string, error)
	}{
		{"caiyun", caiyun},
		{"google", google},
		// {"youdao", youdao},  // disabled: youdao's API needs a dynamic sign param
	}
	if microsoftCfg.IsValid() {
		chain = append(chain, struct {
			name string
			fn   func(context.Context, string, string, []string) (map[string]string, error)
		}{"microsoft", func(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
			return microsoftTranslate(ctx, from, to, lines, microsoftCfg)
		}})
	}
	if deepLCfg.IsValid() {
		chain = append(chain, struct {
			name string
			fn   func(context.Context, string, string, []string) (map[string]string, error)
		}{"deepl", func(ctx context.Context, from, to string, lines []string) (map[string]string, error) {
			return deepLTranslate(ctx, from, to, lines, deepLCfg)
		}})
	}
	// Which services are actually in play (for the log line).
	available := map[string]bool{"google": true, "caiyun": true}
	if microsoftCfg.IsValid() {
		available["microsoft"] = true
	}
	if deepLCfg.IsValid() {
		available["deepl"] = true
	}
	for _, svc := range chain {
		if len(missing) == 0 {
			break
		}
		got, err := svc.fn(ctx, from, targetLang(svc.name, target), missing)
		failed := make([]string, 0)
		for _, line := range missing {
			if t, ok := got[line]; ok && t != "" {
				merged[line] = t
				counts[svc.name]++
			} else {
				failed = append(failed, line)
			}
		}
		missing = failed
		if err != nil {
			svcErrs[svc.name] = err
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	// Always log which services were tried and what each did, so a bug can be
	// diagnosed from app.log alone (which of Google/Caiyun/Microsoft/DeepL
	// produced the result, or why they all failed).
	if len(merged) == 0 {
		log.Printf("[translate] %s->%s: 0/%d lines — %s", from, target, len(unique), summarizeServices(counts, svcErrs, available))
	} else {
		log.Printf("[translate] %s->%s: %d/%d lines — %s", from, target, len(merged), len(unique), summarizeServices(counts, svcErrs, available))
	}
	if len(merged) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, fmt.Errorf("沒有可用的翻譯服務")
	}
	return merged, nil
}

// summarizeServices renders, in a stable order, each enabled service's line
// contribution and (when it errored) the error — so you can see exactly which
// of Google/Caiyun/Microsoft/DeepL ran and what happened (e.g.
// "google=0 err:403 caiyun=0 microsoft=308 deepl=0").
func summarizeServices(counts map[string]int, errs map[string]error, available map[string]bool) string {
	order := []string{"google", "caiyun", "microsoft", "deepl"}
	var parts []string
	for _, name := range order {
		if !available[name] {
			continue
		}
		s := fmt.Sprintf("%s=%d", name, counts[name])
		if err, ok := errs[name]; ok {
			s += " err:" + err.Error()
		}
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return "no service enabled"
	}
	return strings.Join(parts, " ")
}
