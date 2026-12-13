//go:build !windows

package service

// directWriteFonts is only meaningful on Windows (DirectWrite). On other
// platforms return nil so the caller falls back to file-name scanning.
func directWriteFonts() []string { return nil }
