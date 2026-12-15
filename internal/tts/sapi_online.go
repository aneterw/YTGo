package tts

import "strings"

// sapiIsOnline reports whether a SAPI voice description represents an
// "Online (Natural)" voice — the neural voices exposed by Windows
// ("Online (Natural) Microsoft HsiaoChen …") or the NaturalVoiceSAPIAdapter
// ("Natural: Microsoft HsiaoChen …").
func sapiIsOnline(desc string) bool {
	d := strings.ToLower(desc)
	return strings.Contains(d, "natural") ||
		strings.Contains(d, "online")
}
