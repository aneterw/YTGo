package main

import (
	"context"
	"embed"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"ytgo/internal/config"
	"ytgo/internal/i18n"
	"ytgo/internal/service"
	"github.com/egoist/mygo"
)

//go:embed ui/index.html
//go:embed ui/app.js
//go:embed ui/native.html
//go:embed ui/native.js
//go:embed ui/vendor/*.js
//go:embed ui/icon.png
//go:embed internal/i18n/*.json
var frontend embed.FS

// var (not const) so build.ps1's -ldflags "-X main.buildID=..." can stamp
// the release version; -X only overrides package-level string variables.
var buildID = "0.7.3"

func main() {
	// app.log: keep a file copy of log output so post-mortem diagnosis is
	// possible even with the windowsgui subsystem (no console window).
	if dir, err := os.UserConfigDir(); err == nil {
		logDir := filepath.Join(dir, "YTGo", "logs")
		_ = os.MkdirAll(logDir, 0755)
		if f, err := os.OpenFile(filepath.Join(logDir, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
			log.SetOutput(io.MultiWriter(f, os.Stderr))
		}
	}

	log.Printf("YTGo starting, build=%s, %s %s @ %s", buildID, runtime.GOOS, runtime.Version(), time.Now().Format(time.RFC3339))
	service.BuildID = buildID

	mygo.SetFrontend(frontend)

	cfg, _ := config.Load()
	i18n.Init(cfg.Language)

	mygo.Bind(service.SearchService{})
	mygo.Bind(service.HistoryService{})
	mygo.Bind(service.SubscriptionService{})
	mygo.Bind(service.SessionService{})
	mygo.Bind(service.SettingsService{})
	mygo.Bind(service.I18nService{})
	mygo.Bind(service.LifecycleService{})
	mygo.Bind(service.ThemeService{})
	mygo.Bind(service.LoginService{})
	mygo.Bind(service.SummaryService{})
	mygo.Bind(service.TTSService{})
	mygo.Bind(service.UpdateService{})

	go func() {
		ctx := context.Background()
		_, _ = (service.LoginService{}).RefreshTokenIfNeeded(ctx)
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := (service.LoginService{}).RefreshTokenIfNeeded(ctx); err != nil {
				log.Printf("Warning: token refresh failed: %v", err)
			}
		}
	}()

	playerSvc, err := service.NewPlayerService()
	if err != nil {
		log.Printf("Warning: failed to initialize player: %v", err)
	} else {
		mygo.Bind(playerSvc)
		defer playerSvc.Close()
		// Take over the mygo:// scheme so the app can serve a same-origin
		// media proxy (mygo://localhost/media/stream/N) that streams the
		// current stream's video/audio from YouTube with Range support.
		// Shaka's DASH fetches then stay same-origin and dodge googlevideo's
		// CORS. Also serves the embedded front-end files for all other paths.
		// Must be registered before any window is created.
		if herr := mygo.Protocol.Handle("mygo", playerSvc.AppSchemeHandler(frontend)); herr != nil {
			log.Printf("Warning: failed to register mygo scheme handler: %v", herr)
		} else {
			log.Printf("mygo scheme handler registered (static + /media/ proxy)")
		}
	}

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "YTGo",
			Width:     1700,
			Height:    1050,
			MinWidth:  1000,
			MinHeight: 700,
		})

		if icon, err := frontend.ReadFile("ui/icon.png"); err == nil {
			if err := win.SetIcon(icon); err != nil {
				log.Printf("Warning: failed to set window icon: %v", err)
			}
		}

		win.Page().LoadURL("/ui/index.html")

		// Record the main window so native file/folder dialogs can use it as
		// their parent (a parent-less picker can be hidden/flash on Windows).
		service.SetMainWindow(win)

		if playerSvc != nil {
			playerSvc.SetMainHWND(win.NativeHandle())
			playerSvc.SetPage(win.Page())
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}