package translate

import (
	"os"
	"testing"
)

// TestServicesLive hits the real Google / Caiyun / Youdao endpoints. Opt-in:
// run with YTGO_NET_TEST=1 (and optionally YTGO_NET_TEST_ONLY=google) because
// it needs internet access.
func TestServicesLive(t *testing.T) {
	if os.Getenv("YTGO_NET_TEST") == "" {
		t.Skip("set YTGO_NET_TEST=1 to run live-service tests")
	}
	lines := []string{
		"Microsoft is making a major announcement.",
		"This is the second line of the subtitle.",
		"And this is the third line.",
	}
	from := "en"
	target := "zh-Hant"
	only := os.Getenv("YTGO_NET_TEST_ONLY")
	cases := []struct {
		name string
		fn   serviceFunc
	}{
		{"google", googleTranslate},
		{"caiyun", caiyunTranslate},
		{"youdao", youdaoTranslate},
	}
	for _, svc := range cases {
		if only != "" && only != svc.name {
			continue
		}
		got, err := svc.fn(t.Context(), from, targetLang(svc.name, target), lines)
		if err != nil {
			t.Errorf("%s failed: %v", svc.name, err)
			continue
		}
		if len(got) != len(lines) {
			t.Errorf("%s translated %d/%d lines", svc.name, len(got), len(lines))
		}
	}
}
