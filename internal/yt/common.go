package yt

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func parseJSON(data []byte, v interface{}) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '<' {
		return fmt.Errorf("YouTube 回傳 HTML 而非 JSON，可能被風控攔截")
	}
	if len(trimmed) == 0 {
		return fmt.Errorf("YouTube API 回傳空的回應")
	}
	if err := json.Unmarshal(trimmed, v); err != nil {
		return fmt.Errorf("JSON 解析失敗: %v (前 120 字元: %s)", err, snippet(trimmed, 120))
	}
	return nil
}

func isHTMLResponse(data []byte) bool {
	t := bytes.TrimSpace(data)
	return len(t) > 0 && t[0] == '<'
}

func snippet(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

type YTError struct {
	Code    int
	Message string
}

func (e *YTError) Error() string {
	return e.Message
}