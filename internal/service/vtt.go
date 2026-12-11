package service

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var vttTagRe = regexp.MustCompile(`<[^>]*>`)

func stripVttTags(s string) string {
	return strings.TrimSpace(vttTagRe.ReplaceAllString(s, ""))
}

type vttCue struct {
	time string // the "start --> end" line, kept verbatim
	text string // the cue text (joined lines, no leading blank)
}

// parseVttCues splits a WebVTT document into its cues (time range + text).
// Cue identifiers / the WEBVTT header are ignored.
func parseVttCues(b []byte) []vttCue {
	s := strings.TrimPrefix(string(b), "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var cues []vttCue
	for _, block := range strings.Split(s, "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		timeIdx := -1
		for i, ln := range lines {
			if strings.Contains(ln, "-->") {
				timeIdx = i
				break
			}
		}
		if timeIdx < 0 {
			continue
		}
		var text []string
		for _, ln := range lines[timeIdx+1:] {
			if t := strings.TrimSpace(ln); t != "" {
				text = append(text, t)
			}
		}
		cues = append(cues, vttCue{time: strings.TrimSpace(lines[timeIdx]), text: strings.Join(text, "\n")})
	}
	return cues
}

// mergeVttStacked merges two WebVTT documents that share the same timeline
// (an ASR original and its auto-translation) into one, showing both texts
// stacked per cue (original on top, translation below). Because the two come
// from the same ASR they have identical cue timing, so cues pair by index.
func mergeVttStacked(orig, trans []byte) []byte {
	oc := parseVttCues(orig)
	tc := parseVttCues(trans)
	if len(oc) == 0 {
		return trans
	}
	if len(tc) == 0 {
		return orig
	}
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for i, c := range oc {
		b.WriteString(c.time)
		if c.text != "" {
			b.WriteString("\n" + c.text)
		}
		if i < len(tc) && tc[i].text != "" {
			b.WriteString("\n" + tc[i].text)
		}
		b.WriteString("\n\n")
	}
	return []byte(b.String())
}

// parseVttStart is kept for completeness / tests: the start offset of a cue.
func parseVttStart(timeLine string) time.Duration {
	idx := strings.Index(timeLine, "-->")
	if idx < 0 {
		return 0
	}
	fields := strings.Fields(strings.TrimSpace(timeLine[:idx]))
	if len(fields) == 0 {
		return 0
	}
	return vttTimeToDuration(fields[len(fields)-1])
}

func vttTimeToDuration(s string) time.Duration {
	dot := strings.IndexByte(s, '.')
	if dot >= 0 {
		millis, _ := strconv.Atoi(s[dot+1:])
		if base, err := parseVttHMS(s[:dot]); err == nil {
			return base + time.Duration(millis)*time.Millisecond
		}
		return 0
	}
	base, err := parseVttHMS(s)
	if err != nil {
		return 0
	}
	return base
}

func parseVttHMS(s string) (time.Duration, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, strconv.ErrSyntax
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	sec, _ := strconv.Atoi(parts[2])
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, nil
}
