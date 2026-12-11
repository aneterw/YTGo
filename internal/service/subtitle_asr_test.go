package service

import (
	"reflect"
	"testing"

	"ytgo/internal/yt"
)

func TestASRCandidatesPrefersVideoSource(t *testing.T) {
	info := &yt.VideoInfo{
		Language: "ja",
		AutomaticCaptions: map[string][]yt.Subtitle{
			"ko":       {{Language: "ko"}},
			"en":       {{Language: "en"}, {Language: "en"}},
			"ja-orig":  {{Language: "ja-orig"}},
			"ja":       {{Language: "ja"}, {Language: "ja"}},
		},
	}
	got := asrCandidates(info)
	want := []string{"ja-orig", "ja", "ko", "en"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
	if key := asrSourceKey(info); key != "ja-orig" {
		t.Fatalf("source key = %q, want ja-orig", key)
	}
}

func TestASRCandidatesDeterministicOnTies(t *testing.T) {
	info := &yt.VideoInfo{
		Language: "en",
		AutomaticCaptions: map[string][]yt.Subtitle{
			"ko":      {{Language: "ko"}},
			"en-orig": {{Language: "en-orig"}},
			"fr":      {{Language: "fr"}},
		},
	}
	for i := 0; i < 20; i++ {
		if key := asrSourceKey(info); key != "en-orig" {
			t.Fatalf("iteration %d: source key = %q, want en-orig", i, key)
		}
	}
}

func TestASRCandidatesFallbackWithoutLanguage(t *testing.T) {
	info := &yt.VideoInfo{
		AutomaticCaptions: map[string][]yt.Subtitle{
			"ko":       {{Language: "ko"}},
			"ja-orig":  {{Language: "ja-orig"}, {Language: "ja-orig"}},
			"en-orig":  {{Language: "en-orig"}},
		},
	}
	got := asrCandidates(info)
	want := []string{"en-orig", "ko", "ja-orig"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v, want %v", got, want)
	}
}
