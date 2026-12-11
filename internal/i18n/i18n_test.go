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
		"settings.ai_summary",
		"settings.llm_title",
		"settings.llm_hint",
		"settings.llm_base_url",
		"settings.llm_api_key",
		"settings.llm_model",
		"settings.llm_probe",
		"settings.llm_actions",
		"settings.summary_lang",
		"settings.summary_prompt",
		"settings.summary_prompt_desc",
		"summary.title",
		"summary.back",
		"summary.badge",
		"summary.loading",
		"summary.need_config",
		"summary.clear",
		"summary.cleared",
		"summary.error_title",
		"summary.by_model",
		"summary.generated_at",
		"summary.elapsed",
		"summary.seconds",
		"summary.cached_hit",
		"summary.regen",
		"summary.cleared_title",
		"summary.cleared_desc",
		"settings.thinking",
		"settings.tts_voice",
		"settings.tts_voice_desc",
		"settings.tts_voice_auto",
		"settings.tts_speed",
		"settings.tts_speed_desc",
		"settings.tts_speed_fast",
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
