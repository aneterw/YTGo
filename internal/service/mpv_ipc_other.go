//go:build !windows

package service

import (
	"fmt"
	"os"
)

// ipcEndpoint is unavailable on non-Windows; external players fall back to
// launching with the URL directly.
func ipcEndpoint() string { return "" }

func connectIPC(name string) (*os.File, error) {
	return nil, fmt.Errorf("mpv IPC not supported on this platform")
}
