//go:build linux

package gioapp

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

func setProcessName(name string) {
	b := append([]byte(name), 0)
	_ = unix.Prctl(unix.PR_SET_NAME, uintptr(unsafe.Pointer(&b[0])), 0, 0, 0)
}
