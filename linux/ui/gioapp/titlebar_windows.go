//go:build windows

package gioapp

import (
	"unsafe"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"

	"gioui.org/app"
	"gioui.org/io/event"
	"golang.org/x/sys/windows"
)

type platformWindow struct {
	hwnd    windows.Handle
	light   bool
	applied bool
}

var (
	dwmapi                    = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	dwmwaUseImmersiveDarkMode           = 20
	dwmwaUseImmersiveDarkModeBefore20H1 = 19
	dwmwaCaptionColor                   = 35
	dwmwaTextColor                      = 36
)

func (u *UI) handlePlatformEvent(e event.Event) bool {
	if ve, ok := e.(app.Win32ViewEvent); ok {
		u.platform.hwnd = windows.Handle(ve.HWND)
		u.platform.applied = false
		u.syncTitleBar(u.core.Snapshot())
	}
	return false
}

// syncTitleBar keeps the native Windows title bar in step with Aura's
// appearance setting: dark caption in dark mode, pure white in light mode.
func (u *UI) syncTitleBar(snap appcore.Snapshot) {
	hwnd := u.platform.hwnd
	if hwnd == 0 {
		return
	}
	light := resolveLightAppearance(snap.Cfg.Appearance)
	if u.platform.applied && u.platform.light == light {
		return
	}
	setWindowTitleBarTheme(hwnd, light)
	u.platform.light = light
	u.platform.applied = true
}

func setWindowTitleBarTheme(hwnd windows.Handle, light bool) {
	var dark uint32 = 1
	caption := uint32(0x00121212) // COLORREF 0x00BBGGRR: #121212
	text := uint32(0x00F4F2F2)    // #F2F2F4
	if light {
		dark = 0
		caption = 0x00FFFFFF // white
		text = 0x001E1C1C    // #1C1C1E
	}
	if !setDwmAttribute(hwnd, dwmwaUseImmersiveDarkMode, &dark) {
		_ = setDwmAttribute(hwnd, dwmwaUseImmersiveDarkModeBefore20H1, &dark)
	}
	_ = setDwmAttribute(hwnd, dwmwaCaptionColor, &caption)
	_ = setDwmAttribute(hwnd, dwmwaTextColor, &text)
}

func setDwmAttribute(hwnd windows.Handle, attr uint32, value *uint32) bool {
	r, _, _ := procDwmSetWindowAttribute.Call(
		uintptr(hwnd),
		uintptr(attr),
		uintptr(unsafe.Pointer(value)),
		unsafe.Sizeof(*value),
	)
	return r == 0
}
