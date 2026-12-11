package service

import (
	"context"
	"fmt"
	"strings"

	"ytgo/internal/tts"
)

type TTSService struct{}

// Synthesize turns text into a neural-voice mp3 (Microsoft Edge TTS, free,
// no API key) and returns the audio base64-encoded for playback as a
// data:audio/mpeg URL. `lang` is one of zh-Hant, zh-Hans, en, ja. `voice`
// is an Edge neural-voice id or ""/`auto` for the language's preferred male
// voice; `speed` is a speed-factor string ("" uses the default 1.15).
func (TTSService) Synthesize(ctx context.Context, text, lang, voice, speed string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("沒有可朗讀的文字")
	}
	const maxText = 6000
	if len(text) > maxText {
		text = text[:maxText]
	}
	return tts.Synthesize(ctx, text, lang, voice, speed)
}

// VoiceOptions lists the selectable narrator voices for a summary language.
func (TTSService) VoiceOptions(lang string) []tts.VoiceOption {
	return tts.VoiceOptions(lang)
}
