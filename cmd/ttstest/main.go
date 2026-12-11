package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ytgo/internal/tts"
)

func main() {
	// ~1500 CJK chars to force multiple chunks (limit is 3000 bytes ≈ 1000
	// chars), matching a realistic summary read-aloud length.
	var b strings.Builder
	for i := 0; i < 75; i++ {
		b.WriteString("第")
		b.WriteString(string(rune('一' + i%9)))
		b.WriteString("段內容總結，涵蓋影片主要論點、背景脈絡與結論啟示，供朗讀測試使用。")
	}
	text := b.String()
	fmt.Printf("text length: %d chars (%d bytes)\n", len(text), len([]byte(text)))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	start := time.Now()
	b64, err := tts.Synthesize(ctx, text, "zh-Hant", "auto", "1.15")
	if err != nil {
		fmt.Println("FAIL:", err)
		os.Exit(1)
	}
	audio, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		fmt.Println("FAIL: decode:", err)
		os.Exit(1)
	}
	path := filepath.Join(os.TempDir(), "ytgo-tts-long.mp3")
	if err := os.WriteFile(path, audio, 0o644); err != nil {
		fmt.Println("FAIL: write:", err)
		os.Exit(1)
	}
	// 48kbps CBR: 6 KB/s.
	secs := len(audio) * 8 / 48000
	fmt.Printf("OK: %s (mp3 %d bytes ≈ %ds audio, synth took %.1fs)\n", path, len(audio), secs, time.Since(start).Seconds())
}
