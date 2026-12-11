package i18n

import "testing"

func TestNewKeysExistInAllLocales(t *testing.T) {
	keys := []string{
		"subscriptions.official_title",
		"subscriptions.official_empty",
		"subscriptions.official_hint",
		"subscriptions.official_error",
		"subscriptions.local_title",
		"settings.oauth_hint",
		"settings.oauth_client_id",
		"settings.oauth_client_secret",
		"settings.oauth_redirect_uri",
	}
	for _, lang := range []string{"en", "zh-TW", "zh-CN"} {
		if err := Init(lang); err != nil {
			t.Fatalf("Init(%s): %v", lang, err)
		}
		all := GetAll()
		for _, key := range keys {
			val, ok := all[key]
			if !ok || val == "" {
				t.Errorf("%s missing key %q", lang, key)
			}
		}
	}
}
