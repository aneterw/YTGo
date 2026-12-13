//go:build windows

package service

import (
	"strings"
	"syscall"
	"unsafe"
)

// Windows DirectWrite enumeration of installed font families, returning each
// family's LOCALIZED display name for the user's default locale — the same
// Word/Excel-style names (e.g. 新細明體 / 微軟正黑體 on a zh-TW system) that
// GDI's EnumFontFamiliesEx does not provide (GDI returns the raw English
// family names). Modeled after the YTDual Tauri app's system_fonts.rs.
//
// COM vtable indices are the "classic" DirectWrite layout; GetSystemFont
// Collection takes its out-param first (matching winapi's RIDL ordering).

var (
	dwriteProc = syscall.NewLazyDLL("dwrite.dll").NewProc("DWriteCreateFactory")
	localeProc = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
	coInitProc = syscall.NewLazyDLL("ole32.dll").NewProc("CoInitializeEx")
)

// winGuid is the 16-byte IID layout DWriteCreateFactory expects.
type winGuid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// IID_IDWriteFactory.
var iidIDWriteFactory = winGuid{
	Data1: 0xb859ee5a, Data2: 0xd838, Data3: 0x4b5b,
	Data4: [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48},
}

// comRelease calls IUnknown::Release (vtable[2]) on a COM object.
func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	syscall.SyscallN((*(*[256]uintptr)(unsafe.Pointer(vtbl)))[2], obj)
}

// comCall invokes vtable[idx] on a COM object, passing obj (this) plus the
// extra args. Returns the first return value (HRESULT, or a value such as a
// UINT32 count).
func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := (*(*[256]uintptr)(unsafe.Pointer(vtbl)))[idx]
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// dwLocalizedName returns the localized family name for the user's locale
// (falling back to en-US, then the first name), or "" on any error.
func dwLocalizedName(names, localePtr uintptr) string {
	var idx uint32
	var exists int32
	comCall(names, 4, localePtr, uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&exists)))
	if exists == 0 {
		enw, _ := syscall.UTF16PtrFromString("en-US")
		var enIdx, enExists uint32
		comCall(names, 4, uintptr(unsafe.Pointer(enw)), uintptr(unsafe.Pointer(&enIdx)), uintptr(unsafe.Pointer(&enExists)))
		if enExists != 0 {
			idx = enIdx
		} else {
			idx = 0
		}
	}
	var slen uint32
	if hr := comCall(names, 7, uintptr(idx), uintptr(unsafe.Pointer(&slen))); hr != 0 {
		return ""
	}
	buf := make([]uint16, slen+1)
	comCall(names, 8, uintptr(idx), uintptr(unsafe.Pointer(&buf[0])), uintptr(slen))
	if slen == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:slen])
}

// directWriteFonts lists installed font-family localized names. Returns an
// empty slice on any failure so the caller falls back to file-name scanning.
func directWriteFonts() []string {
	// DirectWrite objects need COM initialized for the calling thread.
	coInitProc.Call(0, 2) // COINIT_APARTMENTTHREADED

	// User default locale (e.g. "zh-TW") as a NUL-terminated wide string; the
	// buffer is kept alive for the whole loop via this local.
	localeBuf := make([]uint16, 86)
	localePtr := uintptr(0)
	if l, _, _ := localeProc.Call(uintptr(unsafe.Pointer(&localeBuf[0])), 86); l > 0 {
		localePtr = uintptr(unsafe.Pointer(&localeBuf[0]))
	}

	var factory uintptr
	if hr, _, _ := dwriteProc.Call(1, uintptr(unsafe.Pointer(&iidIDWriteFactory)), uintptr(unsafe.Pointer(&factory))); hr != 0 || factory == 0 {
		return nil
	}
	defer comRelease(factory)

	// GetSystemFontCollection (IDWriteFactory vtable[3]); out-param first.
	var collection uintptr
	if hr := comCall(factory, 3, uintptr(unsafe.Pointer(&collection)), 0); hr != 0 || collection == 0 {
		return nil
	}
	defer comRelease(collection)

	// GetFontFamilyCount (IDWriteFontCollection vtable[3]) -> UINT32.
	count := uint32(comCall(collection, 3))

	out := make([]string, 0, count)
	for i := uint32(0); i < count; i++ {
		// GetFontFamily (vtable[4]) -> IDWriteFontFamily (AddRef'd).
		var family uintptr
		if hr := comCall(collection, 4, uintptr(i), uintptr(unsafe.Pointer(&family))); hr != 0 || family == 0 {
			continue
		}
		// GetFamilyNames (IDWriteFontFamily vtable[6]) -> IDWriteLocalizedStrings.
		var names uintptr
		if hr2 := comCall(family, 6, uintptr(unsafe.Pointer(&names))); hr2 != 0 || names == 0 {
			comRelease(family)
			continue
		}
		name := dwLocalizedName(names, localePtr)
		comRelease(names)
		comRelease(family)
		if name == "" || strings.HasPrefix(name, "@") {
			continue
		}
		out = append(out, name)
	}
	return out
}
