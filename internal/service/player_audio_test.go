package service

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ytgo/internal/config"
	"ytgo/internal/yt"
)

// TestBuildStreamListPicksSourceLanguageAudio replays the real yt-dlp dump of
// DSvRpiV_m7w (TBS NEWS DIG, language=ja): its format list carries both a
// Japanese original track and a higher-bandwidth English auto-dub, so the
// legacy "sort by bandwidth, take [0]" logic selected English audio.
// testdata/DSvRpiV_m7w.json is that dump with the caption/subtitle maps
// stripped.
func TestBuildStreamListPicksSourceLanguageAudio(t *testing.T) {
	raw, err := os.ReadFile("testdata/DSvRpiV_m7w.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var info yt.VideoInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	// Replicates yt.classifyFormats (unexported in package yt).
	for i := range info.Formats {
		f := &info.Formats[i]
		f.IsDASH = strings.Contains(f.Protocol, "dash") || strings.Contains(f.Protocol, "m3u8_native")
		f.HasVideo = f.VCodec != "none" && f.VCodec != ""
		f.HasAudio = f.ACodec != "none" && f.ACodec != ""
	}
	if info.Language != "ja" {
		t.Fatalf("fixture language = %q, want ja", info.Language)
	}

	cfg := &config.Config{PreferQuality: 1080, PreferCodec: "av01"}
	p := &PlayerService{}
	streams, err := p.buildStreamList(&info, cfg)
	if err != nil {
		t.Fatalf("buildStreamList: %v", err)
	}
	if len(streams) == 0 || streams[0].AudioURL == "" {
		t.Fatal("no streams or empty AudioURL")
	}

	findFormat := func(url string) *yt.Format {
		for i := range info.Formats {
			if info.Formats[i].URL == url {
				return &info.Formats[i]
			}
		}
		return nil
	}

	got := findFormat(streams[0].AudioURL)
	if got == nil {
		t.Fatalf("AudioURL %q not found in format list", streams[0].AudioURL)
	}
	if got.Language != "ja" {
		t.Errorf("AudioURL format id=%s lang=%q note=%q, want Japanese (ja) source track",
			got.FormatID, got.Language, got.FormatNote)
	}
	if !strings.Contains(strings.ToLower(got.FormatNote), "original") {
		t.Errorf("AudioURL format id=%s note=%q, want the original track", got.FormatID, got.FormatNote)
	}

	// verifyStream probes p.audioCandidates in order — it must start with the
	// same source-language track.
	if len(p.audioCandidates) == 0 {
		t.Fatal("audioCandidates empty")
	}
	if p.audioCandidates[0].URL != streams[0].AudioURL {
		c0 := p.audioCandidates[0]
		t.Errorf("audioCandidates[0] id=%s lang=%q, want same as streams[0] audio",
			c0.FormatID, c0.Language)
	}
	// A failed probe on the winner must fall back to the next Japanese track,
	// never straight to the English dub — so every source-language track has
	// to precede the dubs in probe order.
	if len(p.audioCandidates) < 2 {
		t.Fatalf("audioCandidates has %d entries, want several", len(p.audioCandidates))
	}
	for i, c := range p.audioCandidates {
		if c.Language == "ja" {
			continue
		}
		for _, later := range p.audioCandidates[i+1:] {
			if later.Language == "ja" {
				t.Errorf("audioCandidates[%d] lang=%q precedes a later ja track id=%s (probe order must keep all ja first)",
					i, c.Language, later.FormatID)
			}
		}
		break
	}
	// AudioBackup rotation (CDN retry) must also start at the source track.
	if len(streams[0].AudioBackup) == 0 || streams[0].AudioBackup[0] != streams[0].AudioURL {
		t.Errorf("AudioBackup[0] = %q, want source track first", firstOf(streams[0].AudioBackup))
	}
}

func firstOf(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}
