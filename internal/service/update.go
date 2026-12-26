package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ytgo/internal/xproc"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows/registry"
)

// UpdateService implements the in-app updater: it queries GitHub Releases for
// a newer version than the running build, downloads the installer with
// progress reporting, and hands off to a hidden helper script that runs the
// Inno Setup package (UAC prompt) and relaunches the app afterwards.
type UpdateService struct{}

const updateRepo = "aneterw/YTGo"

type releaseInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
}

var (
	updateMu   sync.Mutex
	lastUpdate *updateInfo

	progress struct {
		mu       sync.Mutex
		active   bool
		done     bool
		err      string
		received int64
		total    int64
	}
)

type updateInfo struct {
	version string
	url     string
	size    int64
}

// parseVersion returns the numeric parts of a version string. ok is false for
// non-semver strings such as the dev BuildID "2026-12-10e".
func parseVersion(s string) ([]int, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return nil, false
	}
	out := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

// versionLess reports whether a < b (zero-padding shorter sequences).
func versionLess(a, b []int) bool {
	for i := 0; i < len(a) || i < len(b); i++ {
		av, bv := 0, 0
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			return av < bv
		}
	}
	return false
}

// CheckForUpdate queries GitHub for the latest release and reports whether it
// is newer than the running build. Network failures surface as an error so the
// caller can stay silent; "no update" is a normal result, not an error.
func (UpdateService) CheckForUpdate(ctx context.Context) (*releaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET",
		"https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "YTGo/"+BuildID)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API: HTTP %d", resp.StatusCode)
	}

	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name            string `json:"name"`
			BrowserDownload string `json:"browser_download_url"`
			Size            int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return nil, err
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	latestParts, ok := parseVersion(latest)
	if !ok {
		return nil, fmt.Errorf("unparsable release tag %q", rel.TagName)
	}

	// Non-semver local builds (dev BuildIDs like "2026-12-10e") are treated as
	// older than any published release so testers still get the prompt.
	local, localOK := parseVersion(BuildID)
	available := !localOK || versionLess(local, latestParts)

	info := &releaseInfo{Available: available, Version: latest}
	for _, a := range rel.Assets {
		if strings.HasPrefix(a.Name, "YTGo-Setup-") && strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
			info.URL = a.BrowserDownload
			info.Size = a.Size
			break
		}
	}
	if available && info.URL == "" {
		return nil, fmt.Errorf("release %s has no installer asset", rel.TagName)
	}

	updateMu.Lock()
	if available && info.URL != "" {
		lastUpdate = &updateInfo{version: info.Version, url: info.URL, size: info.Size}
	} else {
		lastUpdate = nil
	}
	updateMu.Unlock()

	log.Printf("[Update] check: local=%s latest=%s available=%v", BuildID, latest, available)
	return info, nil
}

// GetProgress reports the download state for the frontend's progress bar.
func (UpdateService) GetProgress(ctx context.Context) (map[string]any, error) {
	progress.mu.Lock()
	defer progress.mu.Unlock()
	pct := 0.0
	if progress.total > 0 {
		pct = float64(progress.received) / float64(progress.total) * 100
	}
	return map[string]any{
		"active":   progress.active,
		"done":     progress.done,
		"error":    progress.err,
		"received": progress.received,
		"total":    progress.total,
		"percent":  pct,
	}, nil
}

// DownloadAndInstall downloads the installer flagged by the last successful
// CheckForUpdate, then launches a hidden helper script and exits this process.
// The helper waits for the app to go away, runs the installer (/SILENT, UAC),
// and relaunches ytgo.exe when it finishes (or when the user declines UAC).
func (UpdateService) DownloadAndInstall(ctx context.Context) (map[string]any, error) {
	updateMu.Lock()
	info := lastUpdate
	updateMu.Unlock()
	if info == nil {
		return nil, fmt.Errorf("no update available; call CheckForUpdate first")
	}

	progress.mu.Lock()
	progress.active, progress.done, progress.err = true, false, ""
	progress.received, progress.total = 0, info.size
	progress.mu.Unlock()

	log.Printf("[Update] downloading %s (%d bytes)", info.url, info.size)
	if err := downloadToFile(ctx, info.url, info.version, info.size); err != nil {
		progress.mu.Lock()
		progress.active, progress.err = false, err.Error()
		progress.mu.Unlock()
		log.Printf("[Update] download FAILED: %v", err)
		return nil, err
	}

	progress.mu.Lock()
	progress.active, progress.done = false, true
	progress.mu.Unlock()

	exePath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locate running exe: %w", err)
	}
	setupPath := filepath.Join(os.TempDir(), "YTGo-Setup-"+info.version+".exe")
	if err := launchInstallHelper(setupPath, exePath); err != nil {
		progress.mu.Lock()
		progress.active, progress.done, progress.err = false, false, err.Error()
		progress.mu.Unlock()
		return nil, err
	}

	log.Printf("[Update] helper launched for %s; exiting to let installer run", setupPath)
	// Give the frontend one last poll to see done=100% before the process goes
	// away, then quit so the installer can replace ytgo.exe.
	go func() {
		time.Sleep(1200 * time.Millisecond)
		mygo.App.Exit(0)
	}()
	return map[string]any{"ok": true}, nil
}

func downloadToFile(ctx context.Context, url, version string, total int64) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "YTGo/"+BuildID)

	client := &http.Client{Timeout: 0} // progress needs no overall deadline
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > 0 {
		total = resp.ContentLength
		progress.mu.Lock()
		progress.total = total
		progress.mu.Unlock()
	}

	dst := filepath.Join(os.TempDir(), "YTGo-Setup-"+version+".exe")
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, 64*1024)
	var received int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			received += int64(n)
			progress.mu.Lock()
			progress.received = received
			progress.mu.Unlock()
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if total > 0 && received != total {
		return fmt.Errorf("download incomplete: %d/%d bytes", received, total)
	}
	return f.Sync()
}

// installedExePath resolves where the Inno Setup package deploys ytgo.exe by
// reading the uninstall entry's InstallLocation. Returns "" when YTGo was never
// installed via the setup package (pure portable / temp runs), so callers can
// fall back to the path of the running exe.
func installedExePath() string {
	const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\{8F2C7A41-YTGO-4E70-9C2D-YTGO00000001}_is1`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	loc, _, err := k.GetStringValue("InstallLocation")
	if err != nil || loc == "" {
		return ""
	}
	p := filepath.Join(loc, "ytgo.exe")
	if fi, err := os.Stat(p); err != nil || fi.IsDir() {
		return ""
	}
	return p
}

// launchInstallHelper writes a tiny .cmd helper and starts it hidden. The
// helper waits one second (the app exits right after), runs the installer, and
// relaunches the app: the installed copy after a successful upgrade (so
// portable/temp launches also come back on the new build), or the original
// path when the user cancels UAC or the install fails.
func launchInstallHelper(setupPath, exePath string) error {
	relaunch := installedExePath()
	if relaunch == "" {
		relaunch = exePath
	}
	batPath := filepath.Join(os.TempDir(), "ytgo-update-helper.cmd")
	script := fmt.Sprintf("@echo off\r\n"+
		"timeout /T 1 /NOBREAK >NUL\r\n"+
		"start \"\" /WAIT %q /SILENT /SUPPRESSMSGBOXES\r\n"+
		"if errorlevel 1 (start \"\" %q) else (start \"\" %q)\r\n",
		setupPath, exePath, relaunch)
	if err := os.WriteFile(batPath, []byte(script), 0o644); err != nil {
		return err
	}

	cmd := exec.Command("cmd", "/C", batPath)
	xproc.Hide(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start install helper: %w", err)
	}
	return nil
}
