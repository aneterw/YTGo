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

// SynthesizeOne synthesizes a single text chunk with Edge TTS and returns a
// SpeechSegment. The UI calls this per-chunk so it can start playback of
// chunk 1 while chunks 2..n are synthesized in the background.
func (TTSService) SynthesizeOne(ctx context.Context, text, lang, voice, speed string) (tts.SpeechSegment, error) {
	return tts.SynthesizeOne(ctx, text, lang, voice, speed)
}

// SplitForSpeech splits plain text into the chunks the UI synthesizes one by
// one: first chunk short (~200 chars) for a fast start, the rest merged to
// ~500 chars. Returns an empty slice when the text fits in a single request.
func (TTSService) SplitForSpeech(text string) []string {
	return tts.SplitForSpeech(text)
}

// ClearCache deletes every cached tts mp3 (used when the user clears the
// summary so a re-read synthesizes fresh audio).
func (TTSService) ClearCache() error {
	return tts.ClearCache()
}

// SapiSpeak starts reading text aloud with the Windows SAPI 5 engine
// (system voices plus NaturalVoiceSAPIAdapter neural voices such as
// HsiaoChen / YunJhe). It plays directly on the audio device — no mp3
// synthesis, near-zero latency. `voice` is a SAPI description substring
// (e.g. "HsiaoChen", "Natural") or ""/"auto" for the preferred Yunyang
// voice. `speed` is the UI speed factor ("1.15").
//
// The call returns immediately after the speech is queued; the frontend
// polls SapiState() to detect the natural end of playback.
func (TTSService) SapiSpeak(ctx context.Context, text, voice, speed string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("沒有可朗讀的文字")
	}
	// A curated voice ID (e.g. "sapi.zh-Hans.m") is translated to the SAPI
	// description substring; "auto"/"" keeps the Yunyang default.
	if tts.SapiVoiceNeedle(voice) != "" {
		voice = tts.SapiVoiceNeedle(voice)
	}
	return tts.SapiSpeak(text, voice, speed)
}

// SapiState returns the SAPI playback state as an int:
// 0 = ready (idle / queue drained), 1 = speaking, 2 = paused, 3 = stopped.
// The frontend polls this once a second; "Ready" for two consecutive polls
// after SapiSpeak means the text has fully finished playing.
func (TTSService) SapiState(ctx context.Context) int {
	v, _ := tts.SapiState()
	return v
}

// SapiStop cancels any in-progress SAPI speech.
func (TTSService) SapiStop(ctx context.Context) error {
	return tts.SapiStop()
}

// SapiVoices lists the curated neural voices offered by the app (one male
// and one female per language) with a Found flag for each, for the
// settings UI.
func (TTSService) SapiVoices(ctx context.Context) []tts.SapiVoiceInfo {
	return tts.SapiVoices()
}

// SapiHasYunyang reports whether the preferred Yunyang Online (Natural)
// voice is available on this machine.
func (TTSService) SapiHasYunyang(ctx context.Context) bool {
	return tts.SapiHasYunyang()
}
