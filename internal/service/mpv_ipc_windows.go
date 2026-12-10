//go:build windows

package service

import (
	"fmt"
	"os"
	"time"
)

// ipcEndpoint returns the named pipe this app's idle mpv exposes for IPC.
// It is stable per app instance (keyed by PID) so the app can reconnect.
func ipcEndpoint() string {
	return fmt.Sprintf(`\\.\pipe\ytgo-mpv-%d`, os.Getpid())
}

// connectIPC opens the named pipe that mpv creates on startup, retrying for a
// few seconds (mpv takes a moment to come up and create the pipe). The pipe is
// opened read-write: a read-only handle cannot write commands back to mpv
// ("Access is denied" on the first loadfile).
func connectIPC(name string) (*os.File, error) {
	if name == "" {
		return nil, fmt.Errorf("no ipc endpoint")
	}
	deadline := time.Now().Add(5 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		if f, err := os.OpenFile(name, os.O_RDWR, 0); err == nil {
			return f, nil
		} else {
			// Some mpv builds expose the pipe as write-only from the client;
			// try that before giving up.
			if f, werr := os.OpenFile(name, os.O_WRONLY, 0); werr == nil {
				return f, nil
			} else {
				lastErr = werr
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	return nil, fmt.Errorf("cannot connect to mpv IPC pipe %q: %w", name, lastErr)
}
