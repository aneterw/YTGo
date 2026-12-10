//go:build !windows

package service

import "errors"

// nativeBrowseFile is unavailable on non-Windows; callers fall back to the
// mygo dialog.
func nativeBrowseFile(owner uintptr, title string, extensions []string) (string, error) {
	return "", errors.New("native browse not supported on this platform")
}
