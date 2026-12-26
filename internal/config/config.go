package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Config struct {
	PlayerPath     string `json:"player_path"`
	PlayerArgs     string `json:"player_args"`
	UseInternal    bool   `json:"use_internal"`
	PlaybackMode   string `json:"playback_mode"`
	MpvPath        string `json:"mpv_path"`

	APIKey         string `json:"api_key"`
	OAuthToken     OAuthToken `json:"oauth_token"`
	OAuthClientID     string `json:"oauth_client_id"`
	OAuthClientSecret string `json:"oauth_client_secret"`
	OAuthRedirectURI  string `json:"oauth_redirect_uri"`
	LLMBaseURL string `json:"llm_base_url"`
	LLMAPITKey string `json:"llm_api_key"`
	LLMModel   string `json:"llm_model"`
	LLMThinking string `json:"llm_thinking"`
	// LLMTemperature controls randomness. Nil means "use the default 0.3"
	// (older configs without the field); 0 = factual, 1 = wild.
	LLMTemperature *float64 `json:"llm_temperature,omitempty"`
	SummaryLang   string `json:"summary_lang"`
	SummaryPrompt string `json:"summary_prompt"`
	TTSVoice      string `json:"tts_voice"`
	SapiVoice     string `json:"sapi_voice"`
	TTSSpeed      string `json:"tts_speed"`
	CookiesAll     map[string]string `json:"cookies_all,omitempty"`

	Theme         string  `json:"theme"`
	Language      string  `json:"language"`
	DualSubtitle  bool    `json:"dual_subtitle"`
	DualTargetLang string `json:"dual_target_lang"`
	DefaultSubLang string `json:"default_sub_lang"`
	PreferQuality int     `json:"prefer_quality"`
	PreferCodec   string  `json:"prefer_codec"`
	AutoPlay      bool    `json:"auto_play"`
	Volume        float64 `json:"volume"`

	Hwdec       string `json:"hwdec"`
	VORenderer  string `json:"vo_renderer"`

	// Subtitle appearance (font/size/color/background/position) shared by the
	// native player and applied to mpv's sub-* options. Zero/empty fields mean
	// "use the player's built-in default".
	SubtitleStyle SubtitleStyle `json:"subtitle_style"`

	// Microsoft Translator (BYOK - 選用備援)
	MSTranslatorKey      string `json:"ms_translator_key"`
	MSTranslatorEndpoint string `json:"ms_translator_endpoint"`
	MSTranslatorRegion   string `json:"ms_translator_region"`

	// DeepL Translator (BYOK - 選用備援)
	DeepLKey      string `json:"deepl_key"`
	DeepLEndpoint string `json:"deepl_endpoint"` // 可選，預設 api-free.deepl.com

	// YtdlpPath lets the user override where yt-dlp.exe lives (e.g. inside the
	// APP directory). Empty means auto-detect.
	YtdlpPath string `json:"ytdlp_path"`
	// YtdlpVersion records the yt-dlp version we last successfully resolved, so
	// the frontend can show it and prompt updates when it goes stale.
	YtdlpVersion string `json:"ytdlp_version"`
}

type OAuthToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Expiry       int64  `json:"expiry"`
	TokenType    string `json:"token_type"`
}

// SubtitleStyle holds the user's subtitle appearance. Size is px; Bg is a
// 0–100 black-background opacity; Pos is 0 (bottom) – 100 (top). Empty
// Font / Color and zero Size / Bg / Pos mean "not set — use defaults".
type SubtitleStyle struct {
	Font  string `json:"font"`
	Size  int    `json:"size"`
	Color string `json:"color"`
	Bg    int    `json:"bg"`
	Pos   int    `json:"pos"`
}

var defaultConfig = Config{
	PlayerPath:    "",
	PlayerArgs:    "",
	UseInternal:   true,
	PlaybackMode:  "internal",
	OAuthRedirectURI: "http://localhost:8080/callback",
	Theme:         "dark",
	Language:      "zh-TW",
	DualSubtitle:  false,
	DualTargetLang: "en",
	DefaultSubLang: "",
	PreferQuality: 1080,
	PreferCodec:   "av01",
	AutoPlay:      true,
	Volume:        100,
	Hwdec:         "d3d11va-copy",
	VORenderer:    "gpu",
	TTSVoice:      "auto",
	TTSSpeed:      "1.15",
}

// LLMTemperatureValue returns the configured temperature, defaulting to 0.3
// when the field is absent (older config files) or used from Default().
func (c *Config) LLMTemperatureValue() float64 {
	if c.LLMTemperature != nil {
		v := *c.LLMTemperature
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	return 0.3
}

const configFileName = "ytgo_config.json"

var configMu sync.Mutex

func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "YTGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, configFileName), nil
}

func Load() (*Config, error) {
	configMu.Lock()
	defer configMu.Unlock()
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := defaultConfig
			return &cfg, nil
		}
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		fallback := defaultConfig
		return &fallback, nil
	}

	if cfg.OAuthRedirectURI == "" {
		cfg.OAuthRedirectURI = defaultConfig.OAuthRedirectURI
	}
	if cfg.SummaryLang == "" {
		cfg.SummaryLang = "zh-Hant"
	}
	if cfg.LLMThinking == "" {
		cfg.LLMThinking = "auto"
	}
	if cfg.TTSSpeed == "" {
		cfg.TTSSpeed = "1.15"
	}
	if cfg.TTSVoice == "" {
		cfg.TTSVoice = "auto"
	}
	if cfg.Language == "" {
		cfg.Language = defaultConfig.Language
	}
	if cfg.Theme == "" {
		cfg.Theme = defaultConfig.Theme
	}
	if cfg.PreferQuality == 0 {
		cfg.PreferQuality = defaultConfig.PreferQuality
	}
	if cfg.PreferCodec == "" {
		cfg.PreferCodec = defaultConfig.PreferCodec
	}
	if cfg.PlaybackMode == "" {
		cfg.PlaybackMode = defaultConfig.PlaybackMode
	}
	if cfg.Hwdec == "" {
		cfg.Hwdec = defaultConfig.Hwdec
	}
	if cfg.VORenderer == "" {
		cfg.VORenderer = defaultConfig.VORenderer
	}
	if cfg.Volume <= 0 {
		cfg.Volume = defaultConfig.Volume
	}
	if cfg.Volume > 130 {
		cfg.Volume = 130
	}

	return &cfg, nil
}

func (c *Config) Save() error {
	configMu.Lock()
	defer configMu.Unlock()
	path, err := ConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

func Default() *Config {
	return &defaultConfig
}

func (c *Config) IsTokenExpired() bool {
	if c.OAuthToken.Expiry == 0 {
		return true
	}
	return time.Now().Unix() >= c.OAuthToken.Expiry-60
}

func GetAPIKey() string {
	cfg, _ := Load()
	return cfg.APIKey
}

func SetAPIKey(key string) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg.APIKey = key
	return cfg.Save()
}

func GetOAuthToken() *OAuthToken {
	cfg, _ := Load()
	return &cfg.OAuthToken
}

func SetOAuthToken(token *OAuthToken) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg.OAuthToken = *token
	return cfg.Save()
}

func GetCookies() map[string]string {
	cfg, _ := Load()
	cookies := make(map[string]string)
	for k, v := range cfg.CookiesAll {
		if v != "" {
			cookies[k] = v
		}
	}
	return cookies
}

func SetCookies(cookies map[string]string) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg.CookiesAll = cookies
	return cfg.Save()
}

func GetMSTranslatorConfig() (key, endpoint, region string) {
	cfg, _ := Load()
	return cfg.MSTranslatorKey, cfg.MSTranslatorEndpoint, cfg.MSTranslatorRegion
}

func SetMSTranslatorConfig(key, endpoint, region string) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg.MSTranslatorKey = key
	cfg.MSTranslatorEndpoint = endpoint
	cfg.MSTranslatorRegion = region
	return cfg.Save()
}

func GetDeepLConfig() (key, endpoint string) {
	cfg, _ := Load()
	return cfg.DeepLKey, cfg.DeepLEndpoint
}

func SetDeepLConfig(key, endpoint string) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg.DeepLKey = key
	cfg.DeepLEndpoint = endpoint
	return cfg.Save()
}