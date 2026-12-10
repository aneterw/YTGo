package service

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/egoist/mygo"

	"ytgo/internal/config"
	"ytgo/internal/yt"
)

type SettingsService struct{}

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
	cfg.APIKey = existing.APIKey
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