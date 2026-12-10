//go:build !windows

package service

const mpvWindowTitle = "YTGoInternalPlayer"

func findMPVWindow() uintptr { return 0 }

func embedMPVWindow(mainHWND uintptr, videoAreaSet bool, fx, fy, fw, fh float64) bool {
	return false
}

func videoAreaScreen(mainHWND uintptr, fx, fy, fw, fh float64) (int32, int32, int32, int32) {
	return 0, 0, 640, 360
}

func videoRegionScreen(mainHWND uintptr) (int32, int32, int32, int32) {
	return 0, 0, 640, 360
}

func repositionMPVWindow(hwnd uintptr, left, top, w, h int32, topmost bool) {}

func fullscreenScreen(hwnd, mainHWND uintptr) (int32, int32, int32, int32) {
	return 0, 0, 640, 360
}

func fullscreenMPVWindow(hwnd, mainHWND uintptr) {}

func hideMPVWindow() {}