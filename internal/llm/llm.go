// Package llm provides a minimal OpenAI-compatible chat client for the video
// summary feature. A summary is a single request, so large reasoning models
// are fine here: the timeout is generous, 429/5xx responses are retried with
// backoff, and  reasoning output is stripped. When content is empty and the
// model completed, reasoning_content is used as a fallback.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	chatTimeout = 600 * time.Second
	maxAttempts = 4
)

// thinkingBudgets maps the settings values to NVIDIA thinking_budget tokens.
var thinkingBudgets = map[string]int{
	"low":    200,
	"medium": 1024,
	"high":   4096,
}

type Config struct {
	BaseURL string
	APIKey  string
	Model   string
	// Thinking caps reasoning-model thinking: "low"=200, "medium"=1024,
	// "high"=4096, "auto" (empty/unknown) = model default. Sent as
	// NVIDIA's chat_template_kwargs.thinking_budget; other OpenAI-compatible
	// endpoints ignore unknown fields.
	Thinking string
	// Temperature controls randomness: 0 = factual/deterministic, 1 = wild.
	// Zero value (absent) falls back to 0.3 for callers that don't set it.
	Temperature float64
}

func IsConfigured(c Config) bool {
	return strings.TrimSpace(c.BaseURL) != "" &&
		strings.TrimSpace(c.APIKey) != "" &&
		strings.TrimSpace(c.Model) != ""
}

var thinkRe = regexp.MustCompile(`(?is)<think>.*?</think>`)

// StripThink removes reasoning-model <think>…</think> blocks and markdown
// fences so the remaining text is the actual answer.
func StripThink(s string) string {
	s = thinkRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```markdown")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// Chat sends one chat-completion request and returns the assistant message.
// Retriable failures (429 rate limits, 5xx) are retried up to maxAttempts
// with exponential backoff (honoring Retry-After).
func Chat(ctx context.Context, cfg Config, system, user string) (string, error) {
	if !IsConfigured(cfg) {
		return "", fmt.Errorf("請先在設定中填入 LLM Base URL、API Key 與 Model")
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	temp := cfg.Temperature
	if temp == 0 {
		temp = 0.3
	}
	payload := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"temperature": temp,
	}
	if budget, ok := thinkingBudgets[cfg.Thinking]; ok {
		payload["chat_template_kwargs"] = map[string]any{"thinking_budget": budget}
	}
	body, _ := json.Marshal(payload)

	var lastErr error
	retryAfter := time.Duration(0)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			wait := time.Duration(1<<uint(attempt-1)) * 10 * time.Second
			if retryAfter > wait {
				wait = retryAfter
			}
			if wait > 90*time.Second {
				wait = 90 * time.Second
			}
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		content, status, ra, lastErr := doChatOnce(ctx, base, cfg.APIKey, body)
		if lastErr == nil {
			return content, nil
		}
		retryAfter = ra
		if status >= 400 && status < 500 && status != 429 {
			break
		}
	}
	return "", lastErr
}

func doChatOnce(ctx context.Context, base, apiKey string, body []byte) (string, int, time.Duration, error) {
	ctx2, cancel := context.WithTimeout(ctx, chatTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx2, http.MethodPost, base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := (&http.Client{Timeout: chatTimeout}).Do(req)
	if err != nil {
		return "", 0, 0, fmt.Errorf("呼叫 LLM API 失敗: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", 0, 0, fmt.Errorf("讀取 LLM 回應失敗: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		ra := time.Duration(0)
		if v := resp.Header.Get("Retry-After"); v != "" {
			if secs, perr := strconv.Atoi(v); perr == nil && secs > 0 {
				ra = time.Duration(secs) * time.Second
			}
		}
		return "", resp.StatusCode, ra, fmt.Errorf("LLM API 回傳 %d: %s", resp.StatusCode, clip(string(data), 400))
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", 0, 0, fmt.Errorf("解析 LLM 回應失敗: %w", err)
	}
	if len(result.Choices) == 0 {
		return "", 0, 0, fmt.Errorf("LLM 回應沒有 choices")
	}
	msg := result.Choices[0].Message
	out := StripThink(msg.Content)
	if out == "" && msg.ReasoningContent != "" && result.Choices[0].FinishReason == "stop" {
		// Some reasoning models deliver the final answer inside
		// reasoning_content with empty content; only accept it when the
		// model actually finished (not a truncated stream).
		out = StripThink(msg.ReasoningContent)
	}
	if out == "" {
		return "", 200, 0, fmt.Errorf("LLM 回應為空")
	}
	return out, 200, 0, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ListModels returns the model ids offered by an OpenAI-compatible endpoint.
func ListModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("請先填寫 LLM Base URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("LLM API 回傳 %d: %s", resp.StatusCode, clip(string(data), 400))
	}
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("解析模型清單失敗: %w", err)
	}
	ids := make([]string, 0, len(result.Data))
	for _, m := range result.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}
