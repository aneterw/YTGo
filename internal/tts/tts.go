// Package tts synthesizes neural-quality speech with Microsoft Edge's free
// online TTS service (no API key). The client implements the v2 Sec-MS-GEC
// token protocol (CS64 + modified SHA-256, see gec.go) that Microsoft now
// requires; older Go edge-tts libraries that use the v1 token fail with
// "bad handshake".
package tts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

const (
	wssBaseURL       = "wss://speech.platform.bing.com/consumer/speech/synthesize/readaloud/edge/v1"
	gecVersion       = "2-143.0.3650.75"
	originExtension  = "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"
	userAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0"
	audioFormat      = "audio-24khz-48kbitrate-mono-mp3"
	configJSON       = `{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"true","wordBoundaryEnabled":"false"},"outputFormat":"` + audioFormat + `"}}}}`
)

// trustedClientToken (declared in gec.go) must match the value embedded in
// generateSecMSGecV2; both come from the Edge TTS protocol.

// voices maps the app's language codes to ordered neural-voice candidates
// (male, clear and pleasant for article narration). Yunyang is the preferred
// narrator voice per user choice; if a voice is overloaded the next candidate
// is tried, mirroring the backup-voice design of the original Python script.
var voices = map[string][]string{
	"zh-Hant": {"zh-CN-YunyangNeural", "zh-TW-YunJheNeural", "zh-TW-HsiaoChenNeural", "zh-TW-HsiaoYuNeural", "zh-CN-YunxiNeural"},
	"zh-Hans": {"zh-CN-YunyangNeural", "zh-CN-YunxiNeural", "zh-TW-YunJheNeural"},
	"en":      {"en-US-GuyNeural", "en-US-AndrewNeural", "en-US-ChrisNeural", "en-US-EmmaNeural"},
	"ja":      {"ja-JP-KeitaNeural", "ja-JP-DaichiNeural", "ja-JP-ShokoNeural"},
}

// VoiceOption is a selectable narrator voice shown in the settings UI.
type VoiceOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// voiceCatalog is the list of narrator voices offered per summary language.
// The "auto" default uses the language's preferred male voice (first entry of
// `voices`); the user may override it with any of these.
var voiceCatalog = map[string][]VoiceOption{
	"zh-Hant": {
		{ID: "zh-CN-YunyangNeural", Label: "雲揚（男）"},
		{ID: "zh-TW-YunJheNeural", Label: "雲嘉（男·台）"},
		{ID: "zh-TW-HsiaoChenNeural", Label: "曉萱（女·台，最穩定）"},
		{ID: "zh-TW-HsiaoYuNeural", Label: "曉铃（女·台）"},
		{ID: "zh-CN-YunxiNeural", Label: "雲希（女）"},
	},
	"zh-Hans": {
		{ID: "zh-CN-YunyangNeural", Label: "雲揚（男）"},
		{ID: "zh-CN-YunxiNeural", Label: "雲希（女）"},
		{ID: "zh-TW-YunJheNeural", Label: "雲嘉（男）"},
		{ID: "zh-TW-HsiaoChenNeural", Label: "曉萱（女·台，最穩定）"},
	},
	"en": {
		{ID: "en-US-GuyNeural", Label: "Guy（男）"},
		{ID: "en-US-AndrewNeural", Label: "Andrew（男）"},
		{ID: "en-US-ChrisNeural", Label: "Chris（男）"},
		{ID: "en-US-EmmaNeural", Label: "Emma（女）"},
	},
	"ja": {
		{ID: "ja-JP-KeitaNeural", Label: "圭太（男）"},
		{ID: "ja-JP-DaichiNeural", Label: "大智（男）"},
		{ID: "ja-JP-ShokoNeural", Label: "陽葵（女）"},
	},
}

// VoiceOptions returns the selectable narrator voices for a language, falling
// back to the zh-Hant list for unknown codes.
func VoiceOptions(lang string) []VoiceOption {
	if v, ok := voiceCatalog[lang]; ok {
		return v
	}
	return voiceCatalog["zh-Hant"]
}

// parseSpeed turns a configured speed factor (e.g. "1.15") into a clamped
// multiplier; empty or invalid values use the faster-than-default 1.15.
func parseSpeed(speed string) float64 {
	if v, err := strconv.ParseFloat(speed, 64); err == nil && v > 0 {
		if v > 2 {
			v = 2
		}
		if v < 0.5 {
			v = 0.5
		}
		return v
	}
	return 1.15
}

func uuidHex() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:])
}

func muid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

func dateToString() string {
	return time.Now().UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")
}

// escapeSSML makes text safe for an SSML body and strips characters the
// service rejects (vertical tabs from OCR'd text).
func escapeSSML(s string) string {
	s = strings.ReplaceAll(s, "\v", " ")
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// extractPath pulls the "Path" header out of a service frame's header block
// (key:value lines terminated by a blank line).
func extractPath(msg []byte) string {
	for _, line := range bytes.Split(msg, []byte("\r\n")) {
		if p, _, ok := bytes.Cut(line, []byte("Path:")); ok {
			return strings.TrimSpace(string(p))
		}
	}
	return ""
}

// synthesizeChunk streams one (short) text over the v2 WebSocket protocol
// and returns the mp3 payload. The text is already SSML-escaped. `rate` is a
// speed multiplier (1.0 = normal) baked into the SSML prosody.
func synthesizeChunk(ctx context.Context, text, voice string, rate float64) ([]byte, error) {
	pct := int(math.Round((rate - 1) * 100))
	ssml := fmt.Sprintf(
		"<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'>"+
			"<voice name='%s'><prosody pitch='+0%%' rate='%+d%%' volume='+0%%'>%s</prosody></voice></speak>",
		voice, pct, text)

	connID := uuidHex()
	url := fmt.Sprintf("%s?TrustedClientToken=%s&ConnectionId=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s",
		wssBaseURL, trustedClientToken, connID, generateSecMSGec(), gecVersion)

	dialer := websocket.Dialer{HandshakeTimeout: 30 * time.Second}
	hdr := http.Header{}
	hdr.Set("User-Agent", userAgent)
	hdr.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	hdr.Set("Accept-Language", "en-US,en;q=0.9")
	hdr.Set("Pragma", "no-cache")
	hdr.Set("Cache-Control", "no-cache")
	hdr.Set("Origin", originExtension)
	hdr.Set("Cookie", "muid="+muid()+";")

	conn, resp, err := dialer.DialContext(ctx, url, hdr)
	if err != nil {
		detail := ""
		if resp != nil {
			detail = fmt.Sprintf(" (HTTP %d)", resp.StatusCode)
			if b, rErr := io.ReadAll(resp.Body); rErr == nil {
				detail += " " + strings.TrimSpace(string(b))
			}
		}
		return nil, fmt.Errorf("Edge TTS 連線失敗%s: %v", detail, err)
	}
	defer conn.Close()

	ts := dateToString()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(
		"X-Timestamp:"+ts+"\r\n"+
			"Content-Type:application/json; charset=utf-8\r\n"+
			"Path:speech.config\r\n\r\n"+
			configJSON+"\r\n")); err != nil {
		return nil, fmt.Errorf("Edge TTS 設定訊息發送失敗: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte(
		"X-RequestId:"+uuidHex()+"\r\n"+
			"Content-Type:application/ssml+xml\r\n"+
			"X-Timestamp:"+ts+"Z\r\n"+
			"Path:ssml\r\n\r\n"+ssml)); err != nil {
		return nil, fmt.Errorf("Edge TTS SSML 發送失敗: %w", err)
	}

	var audio bytes.Buffer
	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		msgType, msg, err := conn.ReadMessage()
		if err != nil {
			if audio.Len() == 0 {
				return nil, fmt.Errorf("Edge TTS 連線中斷: %v", err)
			}
			break // stream ended early, return what we have
		}
		switch msgType {
		case websocket.TextMessage:
			switch extractPath(msg) {
			case "turn.end":
				return audio.Bytes(), nil
			}
		case websocket.BinaryMessage:
			if len(msg) < 2 {
				continue
			}
			headerLen := int(binary.BigEndian.Uint16(msg[:2]))
			if headerLen > len(msg) {
				continue
			}
			payload := msg[headerLen+2:]
			if len(payload) == 0 {
				continue
			}
			audio.Write(payload)
		}
	}
	if audio.Len() == 0 {
		return nil, fmt.Errorf("未收到語音資料")
	}
	return audio.Bytes(), nil
}

// ttsMaxChunkBytes bounds each SSML request. The service silently rejects
// long single requests (empirically around ~1000 CJK characters), so text is
// split and streamed over one connection per chunk — mirroring the Python
// reference's split_text_by_byte_length. 3000 bytes ≈ 1000 CJK chars, a
// conservative limit.
const ttsMaxChunkBytes = 3000

// splitForTTS splits SSML-escaped text into chunks of at most maxBytes UTF-8
// bytes, cutting at the rightmost newline (else space) within the window and
// never mid-character or mid-XML-entity.
func splitForTTS(text string, maxBytes int) []string {
	data := []byte(text)
	if len(data) <= maxBytes {
		return []string{text}
	}
	var chunks []string
	rest := data
	for len(rest) > maxBytes {
		cut := bytes.LastIndex(rest[:maxBytes], []byte("\n"))
		if cut < 0 {
			cut = bytes.LastIndex(rest[:maxBytes], []byte(" "))
		}
		if cut < 0 {
			cut = maxBytes
		}
		// Back off to a UTF-8 character start (rest[cut] may be a
		// continuation byte).
		for cut > 0 && !utf8.RuneStart(rest[cut]) {
			cut--
		}
		// Don't leave a half-open XML entity ("&amp" without its ";") at the
		// end of this chunk: back up before the entity's '&'.
		if i := bytes.LastIndexByte(rest[:cut], '&'); i >= 0 && !bytes.Contains(rest[i:cut], []byte(";")) {
			cut = i
		}
		if cut <= 0 {
			cut = maxBytes // safety: extremely small windows
		}
		chunk := strings.TrimSpace(string(rest[:cut]))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		rest = rest[cut:]
	}
	if chunk := strings.TrimSpace(string(rest)); chunk != "" {
		chunks = append(chunks, chunk)
	}
	return chunks
}

// synthesizeAll escapes, chunks, and streams the whole text: one WebSocket
// connection per chunk (the service's limit), mp3 bytes concatenated. If a
// later chunk fails after earlier ones succeeded, the partial audio is kept
// rather than discarding the whole read-aloud.
func synthesizeAll(ctx context.Context, text, voice string, rate float64) ([]byte, error) {
	chunks := splitForTTS(escapeSSML(text), ttsMaxChunkBytes)
	var out bytes.Buffer
	var lastErr error
	for i, chunk := range chunks {
		audio, err := synthesizeChunk(ctx, chunk, voice, rate)
		if err != nil {
			if out.Len() > 0 {
				log.Printf("Edge TTS: chunk %d/%d failed, keeping %d bytes of earlier audio: %v", i+1, len(chunks), out.Len(), err)
				return out.Bytes(), nil
			}
			lastErr = err
			break
		}
		out.Write(audio)
	}
	if out.Len() == 0 {
		if lastErr == nil {
			lastErr = fmt.Errorf("語音 %s 輸出為空", voice)
		}
		return nil, lastErr
	}
	return out.Bytes(), nil
}

// Synthesize generates neural-voice mp3 audio of text and returns it
// base64-encoded, ready to be played as a data:audio/mpeg URL (the WebView
// page is not a file:// origin, so local file paths cannot be loaded by
// <audio>). `voice` is an Edge neural-voice id or "" / "auto" for the
// language's preferred male voice; `speed` is a speed-factor string ("" uses
// the default 1.15).
func Synthesize(ctx context.Context, text, lang, voice, speed string) (string, error) {
	rate := parseSpeed(speed)
	audio, err := synthesizeVoiceChain(ctx, text, lang, voice, rate)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(audio), nil
}

// synthesizeVoiceChain tries the voice preference chain (preferred voice
// first, then the language fallback list in case one is rate-limited).
func synthesizeVoiceChain(ctx context.Context, text, lang, voice string, rate float64) ([]byte, error) {
	list, ok := voices[lang]
	if !ok {
		list = voices["zh-Hant"]
	}
	if voice != "" && voice != "auto" {
		list = append([]string{voice}, list...)
	}
	var lastErr error
	for _, v := range list {
		audio, err := synthesizeAll(ctx, text, v, rate)
		if err != nil {
			lastErr = err
			continue
		}
		return audio, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("沒有可用的 TTS 語音")
	}
	return nil, fmt.Errorf("Edge TTS 合成失敗: %w", lastErr)
}

// SpeechSegment is one playable unit of a split summary: its text plus the
// base64-encoded mp3 (and a rough duration in ms so the UI can build a
// seekable timeline without parsing mp3 headers).
type SpeechSegment struct {
	Text       string `json:"text"`
	AudioBase64 string `json:"audio_base64"`
	DurationMs int    `json:"duration_ms"`
	Cached     bool   `json:"cached"`
}

// ttsCacheDir is the on-disk cache of synthesized segments:
// %APPDATA%/YTGo/tts/<sha256(voice|speed|text)>.mp3.
func ttsCacheDir() string {
	roaming := os.Getenv("APPDATA")
	if roaming == "" {
		roaming = filepath.Join(os.TempDir(), "YTGo")
	}
	return filepath.Join(roaming, "YTGo", "tts")
}

func cacheKey(voice, speed, text string) string {
	h := sha256.Sum256([]byte(voice + "|" + speed + "|" + text))
	return hex.EncodeToString(h[:])[:16]
}

// estimateDurationMs gives the UI a play-length for a segment. CJK narration
// runs roughly 4 chars/sec at 1.0x; Latin text faster (~14 words/sec). The
// figure is only used for the seek slider, so an estimate is fine.
func estimateDurationMs(text string, rate float64) int {
	rate = math.Max(rate, 0.5)
	cjk, other := 0, 0
	for _, r := range text {
		switch {
		case r >= 0x2E80 && r <= 0x9FFF, r >= 0xF900 && r <= 0xFAFF, r >= 0x3040 && r <= 0x30FF:
			cjk++
		case unicode.IsSpace(r):
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			other++
		}
	}
	secs := float64(cjk)*0.25 + float64(other)/14.0
	if secs <= 0 {
		secs = 0.3
	}
	return int(secs / rate * 1000)
}

// SplitForSpeech splits plain text into the chunks the UI synthesizes one by
// one: the first chunk is short (~200 chars) for a fast start, the rest are
// merged up to ~500 chars. Returns [] (no split needed) when the text is
// short enough for a single request.
func SplitForSpeech(text string) []string {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) <= ttsMaxChunkBytes {
		return nil
	}
	parts := strings.Split(trimmed, "\n")
	var chunks []string
	first := true
	var cur strings.Builder
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		limit := 200
		if !first {
			limit = 500
		}
		for len(p) > limit {
			cut := lastWordBoundary(p, limit)
			chunks = append(chunks, p[:cut])
			p = strings.TrimLeft(p[cut:], " ")
			first = false
		}
		if p == "" {
			continue
		}
		if cur.Len() > 0 && cur.Len()+len(p) <= (200*3) {
			cur.WriteString(" ")
		} else if !first && cur.Len() > 0 {
			// close the current non-first chunk and start fresh
		}
		if first && cur.Len() == 0 {
			cur.WriteString(p)
			if cur.Len() >= 200 {
				chunks = append(chunks, cur.String())
				cur.Reset()
				first = false
			}
			continue
		}
		if cur.Len()+len(p) > 500 && cur.Len() > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		cur.WriteString(p)
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}
	if len(chunks) <= 1 {
		return nil
	}
	return chunks
}

// lastWordBoundary finds the last space or CJK sentence break at or before
// limit, so a chunk never ends mid-word.
func lastWordBoundary(s string, limit int) int {
	if limit >= len(s) {
		return len(s)
	}
	window := s[:limit]
	cut := strings.LastIndexAny(window, "。！？.!?\n ")
	if cut <= 0 {
		// Fall back to a rune boundary so we never split a UTF-8 character.
		cut = limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
	}
	return cut
}

// SynthesizeOne synthesizes a single text chunk with Edge TTS and returns a
// SpeechSegment. Results are cached on disk so re-reading the same summary
// (or the same chunk after a restart) is instant.
func SynthesizeOne(ctx context.Context, text, lang, voice, speed string) (SpeechSegment, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return SpeechSegment{}, fmt.Errorf("沒有可朗讀的文字")
	}
	rate := parseSpeed(speed)
	list, ok := voices[lang]
	if !ok {
		list = voices["zh-Hant"]
	}
	if voice != "" && voice != "auto" {
		list = append([]string{voice}, list...)
	}
	key := cacheKey(voice, speed, text)
	dir := ttsCacheDir()
	path := filepath.Join(dir, key+".mp3")
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		return SpeechSegment{
			Text:        text,
			AudioBase64: base64.StdEncoding.EncodeToString(data),
			DurationMs:  estimateDurationMs(text, rate),
			Cached:      true,
		}, nil
	}
	var lastErr error
	for _, v := range list {
		audio, err := synthesizeAll(ctx, text, v, rate)
		if err != nil {
			lastErr = err
			continue
		}
		_ = os.MkdirAll(dir, 0o755)
		if werr := os.WriteFile(path, audio, 0o644); werr != nil {
			log.Printf("[tts] cache write %s: %v", key, werr)
		}
		return SpeechSegment{
			Text:        text,
			AudioBase64: base64.StdEncoding.EncodeToString(audio),
			DurationMs:  estimateDurationMs(text, rate),
			Cached:      false,
		}, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("沒有可用的 TTS 語音")
	}
	return SpeechSegment{}, fmt.Errorf("Edge TTS 合成失敗: %w", lastErr)
}

// ClearCache deletes every cached tts mp3 (used when the user clears the
// summary so a re-read synthesizes fresh audio).
func ClearCache() error {
	dir := ttsCacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var firstErr error
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
