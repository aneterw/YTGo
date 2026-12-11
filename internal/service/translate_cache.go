package service

import (
	"encoding/json"
	"os"
)

type translationCache map[string]map[string]string

// The on-disk name predates the LLM removal; existing per-video caches keep
// working, so the file is intentionally not renamed.
func loadTranslationCache(path string) translationCache {
	cache := make(translationCache)
	data, err := os.ReadFile(path)
	if err != nil {
		return cache
	}
	if err := json.Unmarshal(data, &cache); err != nil {
		return make(translationCache)
	}
	return cache
}

func saveTranslationCache(path string, cache translationCache) {
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o644)
}
