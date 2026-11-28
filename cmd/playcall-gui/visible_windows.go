package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

// glfwWindowClass is the class GLFW, under Fyne, gives its windows.
const glfwWindowClass = "GLFW30"

// windowVisible is the router's Visible func on Windows: our window is seen
// when it is shown, not minimized, not cloaked (Windows cloaks the windows of
// other virtual desktops) and at least minShown of it is on a monitor and not
// under other windows. A failure, such as no window of ours yet, is an error,
// and the router then goes by focus.
func windowVisible(context.Context) (bool, error) {
	own := findWindow(uint32(os.Getpid()), glfwWindowClass)
	if own == 0 {
		return false, errors.New("no window of ours found")
	}
	vis, why, err := desktopVisible(own)
	if err == nil {
		slog.Debug("Window visibility", "visible", vis, "why", why)
	}
	return vis, err
}

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	dwmapi = syscall.NewLazyDLL("dwmapi.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procEnumDisplayMonitors      = user32.NewProc("EnumDisplayMonitors")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procGetWindow                = user32.NewProc("GetWindow")
	procGetWindowLongW           = user32.NewProc("GetWindowLongW")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procDwmGetWindowAttribute    = dwmapi.NewProc("DwmGetWindowAttribute")
)

const (
	gwHwndPrev      = 3   // GetWindow: the window above in the z-order
	gwlExStyle      = -20 // GetWindowLong: the extended style
	wsExTransparent = 0x20

	dwmwaExtendedFrameBounds = 9 // the window as drawn, without its invisible resize border
	dwmwaCloaked             = 14

	// maxAbove bounds the walk up the z-order, which another program can
	// change while it runs.
	maxAbove = 10000
)

type hwnd uintptr

// desktopVisible is windowVisible for the window own; why says what decided
// it, for the log.
func desktopVisible(own hwnd) (bool, string, error) {
	switch {
	case !isWindowVisible(own):
		return false, "not shown", nil
	case isIconic(own):
		return false, "minimized", nil
	case isCloaked(own):
		return false, "cloaked (another virtual desktop)", nil
	}
	win, ok := frameRect(own)
	if !ok {
		return false, "", errors.New("window position unknown")
	}
	screens := monitorRects()
	if len(screens) == 0 {
		return false, "", errors.New("no monitors found")
	}
	var above []rect
	h := own
	for n := 0; n < maxAbove; n++ {
		if h = getWindow(h, gwHwndPrev); h == 0 {
			break
		}
		if !coversOthers(h) {
			continue
		}
		if r, ok := frameRect(h); ok {
			above = append(above, r)
		}
	}
	shown := shownFraction(win, screens, above)
	return shown >= minShown, fmt.Sprintf("%.0f%% shown", shown*100), nil
}

// coversOthers reports whether h hides what is under it: it is shown, not
// minimized or cloaked, and not click-through (overlays such as a graphics
// driver's draw over the whole screen that way, mostly transparent).
func coversOthers(h hwnd) bool {
	if !isWindowVisible(h) || isIconic(h) || isCloaked(h) {
		return false
	}
	idx := int32(gwlExStyle) // a negative index, passed as Windows' int
	style, _, _ := procGetWindowLongW.Call(uintptr(h), uintptr(idx))
	return uint32(style)&wsExTransparent == 0
}

// findWindow is the first top-level window of process pid with the class, or
// 0.
func findWindow(pid uint32, class string) hwnd {
	for _, h := range topWindows() {
		if windowPID(h) == pid && className(h) == class {
			return h
		}
	}
	return 0
}

var (
	enumMu      sync.Mutex
	enumWindows []hwnd
	enumScreens []rect
	// The callbacks are made once: Windows keeps each one for good.
	windowCallback = syscall.NewCallback(func(h hwnd, _ uintptr) uintptr {
		enumWindows = append(enumWindows, h)
		return 1
	})
	monitorCallback = syscall.NewCallback(func(_, _ uintptr, r *rect, _ uintptr) uintptr {
		enumScreens = append(enumScreens, *r)
		return 1
	})
)

func topWindows() []hwnd {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumWindows = nil
	procEnumWindows.Call(windowCallback, 0)
	return enumWindows
}

// monitorRects is every monitor's area, in the same pixels as the windows'.
func monitorRects() []rect {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumScreens = nil
	procEnumDisplayMonitors.Call(0, 0, monitorCallback, 0)
	return enumScreens
}

func windowPID(h hwnd) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(uintptr(h), uintptr(unsafe.Pointer(&pid)))
	return pid
}

func className(h hwnd) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func isWindowVisible(h hwnd) bool {
	r, _, _ := procIsWindowVisible.Call(uintptr(h))
	return r != 0
}

func isIconic(h hwnd) bool {
	r, _, _ := procIsIconic.Call(uintptr(h))
	return r != 0
}

func getWindow(h hwnd, cmd uintptr) hwnd {
	r, _, _ := procGetWindow.Call(uintptr(h), cmd)
	return hwnd(r)
}

func isCloaked(h hwnd) bool {
	var cloaked uint32
	hr, _, _ := procDwmGetWindowAttribute.Call(uintptr(h), dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	return hr == 0 && cloaked != 0
}

// frameRect is where h is drawn: DWM's frame bounds, which leave out the
// invisible resize border, or else the window rectangle.
func frameRect(h hwnd) (rect, bool) {
	var r rect
	hr, _, _ := procDwmGetWindowAttribute.Call(uintptr(h), dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r))
	if hr == 0 {
		return r, true
	}
	ok, _, _ := procGetWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}
