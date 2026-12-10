package i18n

import (
	"embed"
	"encoding/json"
	"sync"
)

//go:embed zh-TW.json zh-CN.json en.json
var locales embed.FS

type LocaleMap map[string]string

var (
	currentLocale LocaleMap
	localesCache  map[string]LocaleMap
	mu            sync.RWMutex
	currentLang   string = "zh-TW"
)

func Init(lang string) error {
	mu.Lock()
	defer mu.Unlock()

	if localesCache == nil {
		localesCache = make(map[string]LocaleMap)
		files := []string{"zh-TW.json", "zh-CN.json", "en.json"}
		for _, file := range files {
			data, err := locales.ReadFile(file)
			if err != nil {
				continue
			}
			var m LocaleMap
			if err := json.Unmarshal(data, &m); err != nil {
				continue
			}
			langCode := file[:len(file)-5]
			localesCache[langCode] = m
		}
	}

	if m, ok := localesCache[lang]; ok {
		currentLocale = m
		currentLang = lang
		return nil
	}

	if m, ok := localesCache["zh-TW"]; ok {
		currentLocale = m
		currentLang = "zh-TW"
	}
	return nil
}

func Get(key string) string {
	mu.RLock()
	defer mu.RUnlock()
	if currentLocale != nil {
		if val, ok := currentLocale[key]; ok {
			return val
		}
	}
	return key
}

func GetLang() string {
	mu.RLock()
	defer mu.RUnlock()
	return currentLang
}

func SetLang(lang string) error {
	return Init(lang)
}

func GetAll() LocaleMap {
	mu.RLock()
	defer mu.RUnlock()
	result := make(LocaleMap)
	for k, v := range currentLocale {
		result[k] = v
	}
	return result
}

func GetLocales() []string {
	mu.RLock()
	defer mu.RUnlock()
	langs := make([]string, 0, len(localesCache))
	for k := range localesCache {
		langs = append(langs, k)
	}
	return langs
}