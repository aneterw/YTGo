//go:build windows

package service

import (
	"time"
	"unsafe"

	"syscall"
)

const mpvWindowTitle = "YTGoInternalPlayer"

const (
	wsCaption       = 0x00C00000
	wsThickFrame    = 0x00040000
	wsPopup         = 0x80000000
	wsVisible       = 0x10000000
	hwndTop         = 0
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
	swpFrameChanged = 0x2000
	swHide          = 0
)

const wsExNoActivate = 0x08000000
const wsExTopmost = 0x00000008

var (
	hwndTopmost    = ^uintptr(0)
	hwndNotTopmost = ^uintptr(1)
)

func setMPVTopmost(hwnd uintptr, topmost bool) {
	if hwnd == 0 {
		return
	}
	exStyle, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlExStyle))
	if (exStyle&wsExTopmost != 0) == topmost {
		return
	}
	after := hwndNotTopmost
	if topmost {
		after = hwndTopmost
	}
	procSetWindowPos.Call(hwnd, after, 0, 0, 0, 0,
		uintptr(swpNoMove|swpNoSize|swpNoActivate))
}

var (
	gwlStyle       = -16
	gwlExStyle     = -20
	gwlpHwndParent = -8
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procFindWindow    = user32.NewProc("FindWindowW")
	procGetWindowLong = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLong = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos  = user32.NewProc("SetWindowPos")
	procSetFocus      = user32.NewProc("SetFocus")
	procShowWindow    = user32.NewProc("ShowWindow")

	procGetClientRect     = user32.NewProc("GetClientRect")
	procClientToScreen    = user32.NewProc("ClientToScreen")
	procIsWindow          = user32.NewProc("IsWindow")
	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

const monitorDefaultNearest = 2

func findMPVWindow() uintptr {
	name := syscall.StringToUTF16Ptr(mpvWindowTitle)
	h, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(name)))
	return h
}

func isWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func embedMPVWindow(mainHWND uintptr, videoAreaSet bool, fx, fy, fw, fh float64) bool {
	var hwnd uintptr
	for i := 0; i < 25; i++ {
		hwnd = findMPVWindow()
		if hwnd != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if hwnd == 0 {
		return false
	}

	style, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlStyle))
	style = style&^uintptr(wsCaption)&^uintptr(wsThickFrame) | uintptr(wsPopup) | uintptr(wsVisible)
	procSetWindowLong.Call(hwnd, uintptr(gwlStyle), style)

	exStyle, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlExStyle))
	exStyle = exStyle | wsExNoActivate
	procSetWindowLong.Call(hwnd, uintptr(gwlExStyle), exStyle)

	if mainHWND != 0 {
		procSetWindowLong.Call(hwnd, uintptr(gwlpHwndParent), mainHWND)
	}

	setMPVTopmost(hwnd, false)

	var left, top, w, h int32
	if videoAreaSet {
		left, top, w, h = videoAreaScreen(mainHWND, fx, fy, fw, fh)
	} else {
		left, top, w, h = videoRegionScreen(mainHWND)
	}
	flags := uintptr(swpShowWindow | swpNoActivate | swpFrameChanged)
	procSetWindowPos.Call(hwnd, hwndTop, uintptr(left), uintptr(top), uintptr(w), uintptr(h), flags)
	if mainHWND != 0 {
		procSetFocus.Call(mainHWND)
	}
	return true
}

func videoRegionScreen(mainHWND uintptr) (int32, int32, int32, int32) {
	return videoAreaScreen(mainHWND, 0, 0, 0, 0)
}

func videoAreaScreen(mainHWND uintptr, fx, fy, fw, fh float64) (int32, int32, int32, int32) {
	if mainHWND == 0 {
		return 0, 0, 1280, 720
	}
	var rc winRect
	procGetClientRect.Call(mainHWND, uintptr(unsafe.Pointer(&rc)))
	var pt winPoint
	procClientToScreen.Call(mainHWND, uintptr(unsafe.Pointer(&pt)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw <= 0 || ch <= 0 {
		return 0, 0, 1280, 720
	}
	var w, h int32
	if fw > 0.01 && fh > 0.01 {
		left := pt.X + int32(fx*float64(cw))
		top := pt.Y + int32(fy*float64(ch))
		w = int32(fw * float64(cw))
		h = int32(fh * float64(ch))
		if w >= 100 && h >= 100 {
			return left, top, w, h
		}
	}
	w = cw
	h = w * 9 / 16
	if maxH := ch - 160; h > maxH {
		h = maxH
		w = h * 16 / 9
	}
	left := pt.X + (cw-w)/2
	top := pt.Y
	return left, top, w, h
}

func fullscreenScreen(hwnd, mainHWND uintptr) (int32, int32, int32, int32) {
	src := hwnd
	if src == 0 {
		src = mainHWND
	}
	if src != 0 {
		hmon, _, _ := procMonitorFromWindow.Call(src, monitorDefaultNearest)
		if hmon != 0 {
			var mi monitorInfo
			mi.CbSize = uint32(unsafe.Sizeof(mi))
			if r, _, _ := procGetMonitorInfo.Call(hmon, uintptr(unsafe.Pointer(&mi))); r != 0 {
				m := mi.RcMonitor
				return m.Left, m.Top, m.Right - m.Left, m.Bottom - m.Top
			}
		}
	}
	return 0, 0, 1920, 1080
}

func fullscreenMPVWindow(hwnd, mainHWND uintptr) {
	if hwnd == 0 {
		return
	}
	setMPVTopmost(hwnd, true)
	left, top, w, h := fullscreenScreen(hwnd, mainHWND)
	flags := uintptr(swpNoActivate | swpFrameChanged)
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(left), uintptr(top), uintptr(w), uintptr(h), flags|uintptr(swpShowWindow))
}

func forceMPVBorderless(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	style, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlStyle))
	style = style&^uintptr(wsCaption)&^uintptr(wsThickFrame) | uintptr(wsPopup) | uintptr(wsVisible)
	procSetWindowLong.Call(hwnd, uintptr(gwlStyle), style)
}

func repositionMPVWindow(hwnd uintptr, left, top, w, h int32, topmost bool) {
	if hwnd == 0 {
		return
	}
	// mpv can re-add its caption (title bar) after a file load or vo reconfig;
	// re-strip it every tick so "YTGoInternalPlayer" + min/max/close never
	// leaks out over the app header.
	forceMPVBorderless(hwnd)
	setMPVTopmost(hwnd, topmost)
	flags := uintptr(swpNoActivate | swpFrameChanged | swpNoZOrder)
	after := uintptr(hwndTop)
	if topmost {
		after = hwndTopmost
		flags &^= uintptr(swpNoZOrder)
	}
	procSetWindowPos.Call(hwnd, after, uintptr(left), uintptr(top), uintptr(w), uintptr(h), flags)
}

func hideMPVWindow() {
	if h := findMPVWindow(); h != 0 {
		procShowWindow.Call(h, swHide)
	}
}