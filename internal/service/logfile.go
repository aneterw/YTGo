package service

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// logMu serializes writes to the optional extra log files (native.log etc.).
var logMu sync.Mutex

// Logf appends a timestamped line to a named log file under
// <UserConfigDir>/YTGo/logs/. It is used for front-end diagnostics that the
// user can't easily see (the WebView has no visible console). Safe no-op
// when the log dir cannot be created.
func Logf(name string, format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	logDir := filepath.Join(dir, "YTGo", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(logDir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}
