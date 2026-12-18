//go:build windows

package gioapp

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	errUser32       = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW = errUser32.NewProc("MessageBoxW")
)

// showFatalDialog displays a native message box so failures are visible in the
// GUI-subsystem Windows build, where stderr is not attached to a console.
func showFatalDialog(title, message string) {
	t, err1 := windows.UTF16PtrFromString(title)
	m, err2 := windows.UTF16PtrFromString(message)
	if err1 != nil || err2 != nil {
		return
	}
	const (
		mbOK            = 0x00000000
		mbIconError     = 0x00000010
		mbSetForeground = 0x00010000
		mbTopMost       = 0x00040000
	)
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(m)),
		uintptr(unsafe.Pointer(t)),
		uintptr(mbOK|mbIconError|mbSetForeground|mbTopMost),
	)
}
