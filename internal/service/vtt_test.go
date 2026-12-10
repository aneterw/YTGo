package service

import (
	"strings"
	"testing"
)

func TestMergeVttStacked(t *testing.T) {
	orig := []byte("WEBVTT\n\n00:00:01.000 --> 00:00:04.000\n你好\n\n00:00:04.000 --> 00:00:07.000\n世界\n")
	trans := []byte("WEBVTT\n\n00:00:01.000 --> 00:00:04.000\nHello\n\n00:00:04.000 --> 00:00:07.000\nWorld\n")

	merged := string(mergeVttStacked(orig, trans))

	// First cue must stack original over translation.
	if !strings.Contains(merged, "00:00:01.000 --> 00:00:04.000\n你好\nHello\n") {
		t.Fatalf("first cue not stacked, got:\n%s", merged)
	}
	// Second cue too.
	if !strings.Contains(merged, "00:00:04.000 --> 00:00:07.000\n世界\nWorld\n") {
		t.Fatalf("second cue not stacked, got:\n%s", merged)
	}
	// Still a valid VTT header.
	if !strings.HasPrefix(merged, "WEBVTT") {
		t.Fatalf("missing WEBVTT header:\n%s", merged)
	}
}

func TestMergeVttStackedOneSideEmpty(t *testing.T) {
	orig := []byte("WEBVTT\n\n00:00:01.000 --> 00:00:04.000\n你好\n")
	got := string(mergeVttStacked(orig, nil))
	if !strings.Contains(got, "你好") {
		t.Fatalf("expected original text when translation empty, got:\n%s", got)
	}
}
