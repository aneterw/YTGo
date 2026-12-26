package service

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"ytgo/internal/config"
	"ytgo/internal/translate"
	"ytgo/internal/yt"
)

type SettingsService struct{}

// downloadProgress tracks yt-dlp.exe download state for the UI progress bar.
var downloadProgress struct {
	mu       sync.Mutex
	active   bool
	done     bool
	err      string
	received int64
	total    int64
}

// mainWindow is the app's main window, used as the parent for native dialogs
// so they appear on top (a parent-less native picker can be hidden on Windows).
var mainWindow *mygo.Window

// SetMainWindow records the main window for native file dialogs. Called once
// from main after the window is created.
func SetMainWindow(w *mygo.Window) {
	mainWindow = w
}

func (SettingsService) GetConfig(ctx context.Context) (*config.Config, error) {
	return config.Load()
}

func (SettingsService) SaveConfig(ctx context.Context, cfg *config.Config) error {
	existing, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.PlayerPath == "" {
		cfg.PlayerPath = existing.PlayerPath
	}
	if cfg.Hwdec == "" {
		cfg.Hwdec = existing.Hwdec
	}
	if cfg.VORenderer == "" {
		cfg.VORenderer = existing.VORenderer
	}
	// API Key: 用前端送的值（非空時更新，空則保留磁碟舊值）。
	if cfg.APIKey != "" {
		existing.APIKey = cfg.APIKey
	} else {
		cfg.APIKey = existing.APIKey
	}
	// OAuth token 和 cookies 由各自流程管理（OAuth 登入 / cookie 匯入），
	// 設定頁送來的值不可靠，保留磁碟舊值。
	cfg.OAuthToken = existing.OAuthToken
	cfg.CookiesAll = existing.CookiesAll
	return cfg.Save()
}

func (SettingsService) ResetConfig(ctx context.Context) error {
	cfg := config.Default()
	return cfg.Save()
}

func (SettingsService) GetThemes(ctx context.Context) ([]string, error) {
	return []string{"dark", "light", "auto"}, nil
}

func (SettingsService) GetThemeCSS(ctx context.Context, theme string) (string, error) {
	return "", nil
}

func (SettingsService) ApplyTheme(ctx context.Context, theme string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Theme = theme
	return cfg.Save()
}

func (SettingsService) GetStrings(ctx context.Context, lang string) (map[string]string, error) {
	return nil, nil
}

func (SettingsService) SetLanguage(ctx context.Context, lang string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Language = lang
	return cfg.Save()
}

type ValidationResult struct {
	Valid   bool   `json:"valid"`
	Message string `json:"message"`
}

func (SettingsService) ValidatePath(ctx context.Context, path string) (ValidationResult, error) {
	if path == "" {
		return ValidationResult{Valid: false, Message: "路徑為空"}, nil
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return ValidationResult{Valid: false, Message: "路徑不存在"}, nil
	}
	return ValidationResult{Valid: true, Message: "路徑有效"}, nil
}

func (SettingsService) ValidateSettingsPaths(ctx context.Context, cfg *config.Config) (map[string]any, error) {
	if cfg == nil {
		var err error
		cfg, err = config.Load()
		if err != nil {
			return nil, err
		}
	}

	result := make(map[string]any)

	if cfg.PlayerPath != "" {
		res, _ := SettingsService{}.ValidatePath(ctx, cfg.PlayerPath)
		result["player"] = map[string]any{"valid": res.Valid, "message": res.Message}
	} else {
		result["player"] = map[string]any{"valid": true, "message": "使用內建播放器"}
	}

	if cfg.MpvPath != "" {
		res, _ := SettingsService{}.ValidatePath(ctx, cfg.MpvPath)
		result["mpv"] = map[string]any{"valid": res.Valid, "message": res.Message}
	}

	return result, nil
}

func (SettingsService) BrowseFile(ctx context.Context, title string, fileTypes []string) (string, error) {
	return browseDialog(title, false, fileTypes)
}

func (SettingsService) BrowseFolder(ctx context.Context, title string) (string, error) {
	return browseDialog(title, true, nil)
}

func (SettingsService) ImportCookies(ctx context.Context, filePath string) (map[string]string, error) {
	cookies, err := yt.ImportCookiesFromFile(filePath)
	if err != nil {
		return nil, err
	}
	if len(cookies) == 0 {
		return cookies, fmt.Errorf("未從 %s 讀到任何 YouTube cookie", filePath)
	}
	// Persist so the app (and subtitle yt-dlp) uses them logged in.
	cfg, cerr := config.Load()
	if cerr != nil {
		return cookies, cerr
	}
	cfg.CookiesAll = cookies
	if serr := cfg.Save(); serr != nil {
		return cookies, serr
	}
	log.Printf("[cookies] imported %d cookies from %s", len(cookies), filePath)
	return cookies, nil
}

// SubtitleStats reports the count and total size of stored subtitle files.
func (SettingsService) SubtitleStats(ctx context.Context) (map[string]any, error) {
	count, bytes := yt.SubtitleStats()
	return map[string]any{
		"count":    count,
		"bytes":    bytes,
		"dir":      yt.SubtitlesDir(),
		"size_mb":  fmt.Sprintf("%.1f", float64(bytes)/(1024*1024)),
	}, nil
}

// ValidateCookies checks if the stored YouTube cookies are still valid.
func (SettingsService) ValidateCookies(ctx context.Context) (map[string]any, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	if len(cfg.CookiesAll) == 0 {
		return map[string]any{
			"valid":  false,
			"count":  0,
			"message": "未匯入任何 Cookie",
		}, nil
	}

	// Check key YouTube session cookies
	required := []string{"SID", "SSID", "HSID"}
	missing := make([]string, 0, 3)
	for _, key := range required {
		if cfg.CookiesAll[key] == "" {
			missing = append(missing, key)
		}
	}

	if len(missing) > 0 {
		return map[string]any{
			"valid":  false,
			"count":  len(cfg.CookiesAll),
			"message": fmt.Sprintf("缺少關鍵 Cookie: %v — 請重新匯入", strings.Join(missing, ", ")),
		}, nil
	}

	// Quick validation: try a lightweight YouTube request with these cookies
	cookieHeader := ""
	for k, v := range cfg.CookiesAll {
		if v != "" {
			cookieHeader += fmt.Sprintf("%s=%s; ", k, v)
		}
	}
	if cookieHeader == "" {
		return map[string]any{
			"valid":  false,
			"count":  len(cfg.CookiesAll),
			"message": "Cookie 內容為空",
		}, nil
	}

	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.youtube.com/", nil)
	req.Header.Set("Cookie", strings.TrimSpace(cookieHeader))
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return map[string]any{
			"valid":  false,
			"count":  len(cfg.CookiesAll),
			"message": "驗證失敗 (網路錯誤): " + err.Error(),
		}, nil
	}
	defer resp.Body.Close()

	// If we get a 302 to login page, cookies are expired
	if resp.StatusCode == http.StatusFound && strings.Contains(resp.Header.Get("Location"), "signin") {
		return map[string]any{
			"valid":  false,
			"count":  len(cfg.CookiesAll),
			"message": "Cookie 已過期 — 請重新匯入",
		}, nil
	}

	return map[string]any{
		"valid":  true,
		"count":  len(cfg.CookiesAll),
		"message": fmt.Sprintf("Cookie 有效 (%d 筆)", len(cfg.CookiesAll)),
	}, nil
}

// ClearSubtitles deletes all stored subtitle files and reports how many / how
// much space was freed.
func (SettingsService) ClearSubtitles(ctx context.Context) (map[string]any, error) {
	count, bytes, err := yt.ClearSubtitles()
	if err != nil {
		return nil, err
	}
	log.Printf("[cookies] cleared %d subtitle files (%d bytes)", count, bytes)
	return map[string]any{
		"count":   count,
		"bytes":   bytes,
		"size_mb": fmt.Sprintf("%.1f", float64(bytes)/(1024*1024)),
	}, nil
}

func (SettingsService) GetYTDLPVersion(ctx context.Context) (string, error) {
	return yt.GetYTDLPVersion(), nil
}

// GetYtdlpStatus reports whether a working yt-dlp is available, its resolved
// path, version, and the APP directory where yt-dlp.exe can be placed.
func (SettingsService) GetYtdlpStatus(ctx context.Context) (yt.YtdlpStatus, error) {
	return yt.GetYtdlpStatus(), nil
}

// DownloadYtdlp fetches the latest yt-dlp.exe from GitHub and writes it to the
// APP directory next to ytgo.exe. progress is reported to the caller via the
// returned map chunks (the frontend polls GetYtdlpDownloadProgress).
func (SettingsService) DownloadYtdlp(ctx context.Context) (map[string]any, error) {
	dst := filepath.Join(yt.YtdlpAppDir(), "yt-dlp.exe")
	if dst == "" {
		return nil, fmt.Errorf("無法取得 APP 目錄")
	}

	downloadProgress.mu.Lock()
	downloadProgress.active = true
	downloadProgress.done = false
	downloadProgress.err = ""
	downloadProgress.received = 0
	downloadProgress.total = 0
	downloadProgress.mu.Unlock()

	received := int64(0)
	var total int64
	err := yt.DownloadYtdlp(ctx, dst, func(r, t int64) {
		received = r
		total = t
		downloadProgress.mu.Lock()
		downloadProgress.received = r
		downloadProgress.total = t
		downloadProgress.mu.Unlock()
	})
	if err != nil {
		yt.ResetYtdlpPath()
		downloadProgress.mu.Lock()
		downloadProgress.active = false
		downloadProgress.err = err.Error()
		downloadProgress.mu.Unlock()
		return nil, err
	}

	yt.ResetYtdlpPath()
	downloadProgress.mu.Lock()
	downloadProgress.active = false
	downloadProgress.done = true
	downloadProgress.received = received
	downloadProgress.total = total
	downloadProgress.mu.Unlock()

	return map[string]any{
		"ok":      true,
		"path":    dst,
		"received": received,
		"total":   total,
	}, nil
}

// GetYtdlpDownloadProgress returns the current download state for the UI bar.
func (SettingsService) GetYtdlpDownloadProgress(ctx context.Context) (map[string]any, error) {
	downloadProgress.mu.Lock()
	defer downloadProgress.mu.Unlock()
	pct := 0.0
	if downloadProgress.total > 0 {
		pct = float64(downloadProgress.received) / float64(downloadProgress.total) * 100
	}
	return map[string]any{
		"active":   downloadProgress.active,
		"done":     downloadProgress.done,
		"error":    downloadProgress.err,
		"received": downloadProgress.received,
		"total":    downloadProgress.total,
		"percent":  pct,
	}, nil
}

func (SettingsService) TestMSTranslator(ctx context.Context, key, endpoint, region string) error {
	if key == "" || endpoint == "" || region == "" {
		return fmt.Errorf("缺少必要參數")
	}
	cfg := translate.MicrosoftConfig{
		Key:      key,
		Endpoint: endpoint,
		Region:   region,
	}
	testText := []string{"測試翻譯"}
	_, err := translate.MicrosoftTranslateForTest(ctx, "zh-Hans", "en", testText, cfg)
	return err
}

func (SettingsService) TestDeepL(ctx context.Context, key, endpoint string) error {
	if key == "" {
		return fmt.Errorf("缺少 API Key")
	}
	if endpoint == "" {
		endpoint = "https://api-free.deepl.com/v2/translate"
	}
	cfg := translate.DeepLConfig{
		Key:      key,
		Endpoint: endpoint,
	}
	testText := []string{"測試翻譯"}
	// DeepL uses "ZH" for Chinese source, "EN-US" for English target
	_, err := translate.DeepLTranslateForTest(ctx, "ZH", "EN-US", testText, cfg)
	return err
}

func browseDialog(title string, directory bool, fileTypes []string) (string, error) {
	// 1) mygo dialog first (BiliGo's approach). If it opens and the user
	//    cancels, an empty path (nil error) is returned and we stop here.
	//    If it errors (cannot open), fall back to the native Win32 picker.
	log.Printf("[browse] trying mygo dialog: dir=%v title=%q", directory, title)
	var lastErr error
	{
		var filters []mygo.FileFilter
		if !directory && len(fileTypes) > 0 {
			filters = []mygo.FileFilter{{Name: "可執行檔", Extensions: fileTypes}}
		}
		opts := mygo.OpenDialogOptions{
			Parent:          mainWindow,
			Title:           title,
			Directory:       directory,
			Filters:         filters,
			ShowHiddenFiles: true,
		}
		paths, err := mygo.Dialog.Open(opts)
		if err == nil {
			if len(paths) > 0 {
				log.Printf("[browse] mygo picked: %s", paths[0])
				return paths[0], nil
			}
			log.Printf("[browse] mygo cancelled by user")
			return "", nil
		}
		lastErr = err
	}

	// 2) Native Win32 fallback (files only; directory picks stay mygo).
	if !directory {
		var owner uintptr
		if mainWindow != nil {
			owner = mainWindow.NativeHandle()
		}
		if p, err := nativeBrowseFile(owner, title, fileTypes); err == nil {
			log.Printf("[browse] native picked: %q", p)
			return p, nil
		} else {
			log.Printf("[browse] native failed: %v", err)
		}
	}

	log.Printf("[browse] both mygo and native failed: %v", lastErr)
	return "", lastErr
}