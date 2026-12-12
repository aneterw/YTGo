package yt

import "testing"

// af builds an audio-only Format; bf builds a video-only Format.
func af(id, lang, note, acodec string, tbr float64) Format {
	return Format{FormatID: id, Language: lang, FormatNote: note, ACodec: acodec, VCodec: "none", Bandwidth: tbr, URL: "http://audio/" + id}
}

func bf(id string) Format {
	return Format{FormatID: id, VCodec: "avc1.640028", ACodec: "none", Height: 720, Bandwidth: 2000, URL: "http://video/" + id}
}

func multiAudioInfo(sourceLang string) *VideoInfo {
	info := &VideoInfo{
		ID:       "DSvRpiV_m7w",
		Language: sourceLang,
		Formats: []Format{
			bf("137"),
			// en-US dub: higher bandwidth than every ja track (the old bug)
			af("251-0", "en-US", "English (US), medium", "opus", 106.804),
			af("251-1", "en-US", "English (US) (default), medium", "opus", 106.804),
			af("140-0", "en-US", "English (US), medium", "mp4a.40.2", 129.481),
			// ja original tracks
			af("251-drc", "ja", "Japanese original, medium, DRC", "opus", 105.927),
			af("251-2", "ja", "Japanese original, medium", "opus", 100.133),
			af("251-3", "ja", "Japanese original (default), medium", "opus", 100.133),
			af("140-2", "ja", "Japanese original, medium", "mp4a.40.2", 129.484),
		},
	}
	classifyFormats(info)
	return info
}

// Regression: DSvRpiV_m7w (TBS NEWS DIG) must play the Japanese original
// audio, not the higher-bandwidth English auto-dub.
func TestSelectStreamPicksSourceLanguageAudio(t *testing.T) {
	sel, err := SelectStream(multiAudioInfo("ja"), 1080, "")
	if err != nil {
		t.Fatalf("SelectStream: %v", err)
	}
	if sel.AudioURL != "http://audio/251-drc" {
		t.Errorf("AudioURL = %s, want ja original track (251-drc)", sel.AudioURL)
	}
	if sel.AudioCodec != "opus" {
		t.Errorf("AudioCodec = %s, want opus", sel.AudioCodec)
	}
}

// Even with no top-level language (live streams, sparse metadata) an
// "original"-tagged track must win over the dub.
func TestSelectStreamPrefersOriginalWithoutLanguage(t *testing.T) {
	sel, err := SelectStream(multiAudioInfo(""), 1080, "")
	if err != nil {
		t.Fatalf("SelectStream: %v", err)
	}
	if sel.AudioURL != "http://audio/251-drc" {
		t.Errorf("AudioURL = %s, want original track despite empty language", sel.AudioURL)
	}
}

// Single-language videos (every track tagged "ja") keep legacy behaviour:
// quality/codec-sorted first entry.
func TestSelectStreamSingleLanguageUnchanged(t *testing.T) {
	info := &VideoInfo{
		ID:       "kui-IDso_t4",
		Language: "ja",
		Formats: []Format{
			bf("137"),
			af("249", "ja", "low", "opus", 45.903),
			af("251", "ja", "medium", "opus", 93.818),
			af("251-drc", "ja", "medium, DRC", "opus", 98.989),
		},
	}
	classifyFormats(info)
	sel, err := SelectStream(info, 1080, "")
	if err != nil {
		t.Fatalf("SelectStream: %v", err)
	}
	// legacy order: opus first, highest tbr wins
	if sel.AudioURL != "http://audio/251-drc" {
		t.Errorf("AudioURL = %s, want quality-sorted 251-drc", sel.AudioURL)
	}
}

// Prefix matching: source "en" selects "en-US" tracks, not "ja".
func TestSelectStreamPrefixLanguageMatch(t *testing.T) {
	info := &VideoInfo{
		ID:       "en-video",
		Language: "en",
		Formats: []Format{
			bf("137"),
			af("251-ja", "ja", "Japanese original, medium", "opus", 100.133),
			af("251-en", "en-US", "English (US), medium", "opus", 90.0),
		},
	}
	classifyFormats(info)
	sel, err := SelectStream(info, 1080, "")
	if err != nil {
		t.Fatalf("SelectStream: %v", err)
	}
	if sel.AudioURL != "http://audio/251-en" {
		t.Errorf("AudioURL = %s, want en-US track for source lang en", sel.AudioURL)
	}
}

// Untagged languages (language == "") with an original note still resolve.
func TestSelectStreamUntaggedLanguageUsesOriginalNote(t *testing.T) {
	info := &VideoInfo{
		ID: "untagged",
		Formats: []Format{
			bf("137"),
			af("251-0", "", "English (US), medium", "opus", 106.804),
			af("251-1", "", "Japanese original, medium", "opus", 100.133),
		},
	}
	classifyFormats(info)
	sel, err := SelectStream(info, 1080, "")
	if err != nil {
		t.Fatalf("SelectStream: %v", err)
	}
	if sel.AudioURL != "http://audio/251-1" {
		t.Errorf("AudioURL = %s, want original track", sel.AudioURL)
	}
}

// PromoteSourceAudio must pull EVERY source-language track ahead of the dubs
// so that a failed probe on the winner falls back to the next Japanese track,
// never straight to English.
func TestPromoteSourceAudioAllSourceLangFirst(t *testing.T) {
	formats := []Format{
		af("251-0", "en-US", "English (US), medium", "opus", 106.804),
		af("251-1", "en-US", "English (US) (default), medium", "opus", 106.804),
		af("251-drc", "ja", "Japanese original, medium, DRC", "opus", 105.927),
		af("251-2", "ja", "Japanese original, medium", "opus", 100.133),
		af("140-2", "ja", "Japanese original, medium", "mp4a.40.2", 129.484),
		af("250-0", "en-US", "English (US), low", "opus", 78.5),
	}
	out := PromoteSourceAudio(formats, "ja")
	want := []string{"251-drc", "251-2", "140-2", "251-0", "251-1", "250-0"}
	if len(out) != len(want) {
		t.Fatalf("len = %d, want %d", len(out), len(want))
	}
	for i, id := range want {
		if out[i].FormatID != id {
			t.Errorf("out[%d] = %s, want %s (order: %v)", i, out[i].FormatID, id, idsOf(out))
		}
	}
}

// Source language with no matching tracks keeps the legacy single-winner
// move (no-op when the first format already wins).
func TestPromoteSourceAudioNoMatchLegacy(t *testing.T) {
	formats := []Format{
		af("251-0", "en-US", "English (US), medium", "opus", 106.804),
		af("251-2", "ja", "Japanese original, medium", "opus", 100.133),
	}
	// sourceLang "fr" matches nothing → legacy: first "original"-noted wins.
	out := PromoteSourceAudio(formats, "fr")
	if out[0].FormatID != "251-2" || out[1].FormatID != "251-0" {
		t.Errorf("order = %v, want 251-2 first (legacy original-note winner)", idsOf(out))
	}
}

func idsOf(fs []Format) []string {
	ids := make([]string, len(fs))
	for i, f := range fs {
		ids[i] = f.FormatID
	}
	return ids
}
