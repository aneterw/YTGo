package tts

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitForTTS(t *testing.T) {
	// Short text: single chunk, unchanged.
	if got := splitForTTS("hello", 3000); len(got) != 1 || got[0] != "hello" {
		t.Errorf("short text should be a single chunk, got %q", got)
	}

	// CJK wall (no spaces/newlines): cuts at byte boundary, no broken runes.
	cjk := strings.Repeat("影", 1200) // 3600 bytes
	got := splitForTTS(cjk, 3000)
	total := 0
	for i, c := range got {
		if !utf8.ValidString(c) {
			t.Errorf("chunk %d is not valid UTF-8: %q", i, c)
		}
		if len(c) > 3000 {
			t.Errorf("chunk %d exceeds limit: %d bytes", i, len(c))
		}
		total += len(c)
	}
	if total != len(cjk) {
		t.Errorf("chunks lost data: %d != %d", total, len(cjk))
	}
	if len(got) < 2 {
		t.Errorf("expected multiple chunks, got %d", len(got))
	}

	// Newline preferred as the cut point.
	text := "aaaa\n" + strings.Repeat("b", 2996)
	got = splitForTTS(text, 3000)
	if len(got) != 2 {
		t.Fatalf("expected 2 chunks, got %d: %q", len(got), got)
	}
	if got[0] != "aaaa" {
		t.Errorf("first chunk should cut at the newline, got %q", got[0])
	}

	// Entity integrity: an "&amp;" entity is never split across chunks.
	pad := strings.Repeat("x", 2995)
	etext := pad + " &amp; more"
	got = splitForTTS(etext, 3000)
	for i, c := range got {
		if strings.Contains(c, "&") && !strings.Contains(c, "&amp;") {
			t.Errorf("chunk %d contains a dangling & without its entity: %q", i, c)
		}
	}
}
