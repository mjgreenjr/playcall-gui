package main

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

var (
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procDwmSetWindowAttribute         = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wsPopup      = 0x80000000
	wsVisible    = 0x10000000
	wsExTopmost  = 0x8
	swHide       = 0
	swMinimize   = 6
	swShowNA     = 8 // show without activating
	swRestore    = 9
	dwmwaCloak   = 13
	swpNoActive  = 0x10
	hwndTopmost  = ^uintptr(0) // (HWND)-1
	perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, (HANDLE)-4
)

// testWindow makes a plain borderless window, always on top so the desktop's
// own windows do not cover it, at x, y with size w x h.
func testWindow(t *testing.T, x, y, w, h int32) hwnd {
	t.Helper()
	class, _ := syscall.UTF16PtrFromString("Static")
	title, _ := syscall.UTF16PtrFromString("playcall visibility test")
	r, _, err := procCreateWindowExW.Call(wsExTopmost, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		wsPopup|wsVisible, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 0, 0)
	if r == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	t.Cleanup(func() { procDestroyWindow.Call(r) })
	return hwnd(r)
}

func check(t *testing.T, own hwnd, what string, want bool) {
	t.Helper()
	vis, why, err := desktopVisible(own)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if vis != want {
		t.Errorf("%s: visible=%v (%s), want %v", what, vis, why, want)
	} else {
		t.Logf("%s: visible=%v (%s)", what, vis, why)
	}
}

// Runs the real check against windows on this desktop. Only when asked: it
// shows windows on the screen for a moment.
func TestDesktopVisibleReal(t *testing.T) {
	if os.Getenv("PLAYCALL_TRY_WINDOWS") == "" {
		t.Skip("set PLAYCALL_TRY_WINDOWS=1 to show test windows")
	}
	// A window belongs to the thread that made it, and only that thread can
	// destroy it (in t.Cleanup). Left locked, the thread ends with the test.
	runtime.LockOSThread()
	procSetProcessDpiAwarenessContext.Call(perMonitorV2) // as GLFW does

	pid := uint32(os.Getpid())
	if h := findWindow(pid, "Static"); h != 0 {
		t.Fatalf("found window %x before making one", h)
	}
	own := testWindow(t, 200, 200, 400, 300)
	if h := findWindow(pid, "Static"); h != own {
		t.Fatalf("found %x, want %x", h, own)
	}
	check(t, own, "on top", true)

	procShowWindow.Call(uintptr(own), swMinimize)
	check(t, own, "minimized", false)
	procShowWindow.Call(uintptr(own), swRestore)
	procSetWindowPos.Call(uintptr(own), hwndTopmost, 0, 0, 0, 0, 0x1|0x2|swpNoActive) // SWP_NOSIZE|SWP_NOMOVE
	check(t, own, "restored", true)

	procShowWindow.Call(uintptr(own), swHide)
	check(t, own, "hidden", false)
	procShowWindow.Call(uintptr(own), swShowNA)

	on := uint32(1)
	procDwmSetWindowAttribute.Call(uintptr(own), dwmwaCloak, uintptr(unsafe.Pointer(&on)), 4)
	check(t, own, "cloaked, as on another virtual desktop", false)
	off := uint32(0)
	procDwmSetWindowAttribute.Call(uintptr(own), dwmwaCloak, uintptr(unsafe.Pointer(&off)), 4)
	check(t, own, "uncloaked", true)

	// Windows made later go above it.
	quarter := testWindow(t, 100, 100, 200, 400) // covers x 200-300 of 200-600: a quarter
	check(t, own, "a quarter covered", true)
	procDestroyWindow.Call(uintptr(quarter))

	most := testWindow(t, 100, 100, 340, 400) // x 200-440: 60%
	check(t, own, "60% covered", false)
	procShowWindow.Call(uintptr(most), swMinimize)
	check(t, own, "the covering window minimized", true)
	procDestroyWindow.Call(uintptr(most))

	testWindow(t, 0, 0, 1000, 1000)
	check(t, own, "fully covered", false)
}
