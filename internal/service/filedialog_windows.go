//go:build windows

package service

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var procGetOpenFileNameW = syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW")

// ofnW mirrors Windows' 64-bit OPENFILENAMEW structure. The first two uint32
// make the 8-byte lStructSize (SIZE_T) field; NMaxFile is followed by a 4-byte
// pad so the next pointer stays 8-byte aligned.
type ofnW struct {
	LStructSize     uint32
	_               uint32
	Owner           syscall.Handle
	HInstance       syscall.Handle
	LpstrFilter     *uint16
	LpstrFile       *uint16
	NMaxFile        uint32
	_               uint32
	LpstrInitialDir *uint16
	LpstrTitle      *uint16
	Flags           uint32
	NFileOffset     uint16
	NFileLength     uint16
	LpstrDefExt     *uint16
	LpCustomData    uintptr
	LpfnNotify      uintptr
	PvReserved      uint64
}

// nativeBrowseFile shows a native Win32 file-open dialog and returns the chosen
// path. An empty string (nil error) means the user cancelled. owner is the
// main window HWND so the dialog appears on top of the app (without an owner a
// Win32 picker can open behind the window and "not appear").
func nativeBrowseFile(owner uintptr, title string, extensions []string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Build the filter list. Windows expects a buffer of the form
	// "label\0*.ext1;*.ext2\0所有檔案\0*.*\0\0" — a NUL after each
	// label+pattern pair and a final NUL. We build it as []uint16 by hand:
	// syscall.StringToUTF16 panics on embedded NULs, so each part is encoded
	// separately (each part is NUL-free) and NUL separators are appended.
	var patterns []string
	for _, e := range extensions {
		e = strings.TrimPrefix(e, ".")
		if e == "" {
			continue
		}
		patterns = append(patterns, "*."+e)
	}
	// No extensions passed (JS uses a single-arg call, like BiliGo): infer a
	// sensible default from the title so the picker still filters usefully.
	if len(patterns) == 0 {
		switch {
		case strings.Contains(strings.ToLower(title), "mpv") || strings.Contains(strings.ToLower(title), "執行"):
			patterns = []string{"*.exe"}
		case strings.Contains(strings.ToLower(title), "cookie") || strings.Contains(strings.ToLower(title), "txt"):
			patterns = []string{"*.txt"}
		default:
			patterns = []string{"*.*"}
		}
	}
	label := "mpv 執行檔 (" + strings.Join(patterns, ";") + ")"
	if len(patterns) == 1 && (strings.Contains(patterns[0], "txt") || patterns[0] == "*.*") {
		label = "所有檔案"
	}

	// Each filter part is NUL-free, so StringToUTF16 is safe per-part.
	filterParts := []string{label, strings.Join(patterns, ";"), "所有檔案", "*.*"}
	var filterU []uint16
	for _, p := range filterParts {
		filterU = append(filterU, syscall.StringToUTF16(p)...)
		filterU = append(filterU, 0) // NUL separator
	}
	filterU = append(filterU, 0) // final NUL terminator

	// Keep the backing slices alive for the duration of the blocking call.
	titleU := syscall.StringToUTF16(title)
	fileBuf := make([]uint16, 4096)

	var ofn ofnW
	ofn.LStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.Owner = syscall.Handle(owner)
	ofn.LpstrFilter = &filterU[0]
	ofn.LpstrFile = &fileBuf[0]
	ofn.NMaxFile = uint32(len(fileBuf))
	if title != "" {
		ofn.LpstrTitle = &titleU[0]
	}
	ofn.Flags = 0x0008 // OFN_HIDEREADONLY

	// ret == 0 means the dialog was dismissed (or failed). Check the Win32
	// error code: a value other than ERROR_CANCELLED means the picker could
	// not be shown, which is a real failure (fall back to mygo), not a cancel.
	const errorCancelled = 1223 // ERROR_CANCELLED
	ret, _, rawErr := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret != 0 {
		return syscall.UTF16ToString(fileBuf[:]), nil
	}
	var errno syscall.Errno
	if errors.As(rawErr, &errno) && errno != 0 && errno != errorCancelled {
		return "", fmt.Errorf("GetOpenFileNameW failed: %w", errno)
	}
	return "", nil // user cancelled
}
