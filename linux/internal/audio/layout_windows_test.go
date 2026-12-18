//go:build windows

package audio

import (
	"testing"
	"unsafe"
)

func TestWinMMStructLayout(t *testing.T) {
	ptr := unsafe.Sizeof(uintptr(0))
	if got, want := unsafe.Sizeof(waveHdr{}), 16+4*ptr; got != want {
		t.Fatalf("sizeof(WAVEHDR) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(waveHdr{}.dwFlags), 2*ptr+8; got != want {
		t.Fatalf("offsetof(WAVEHDR.dwFlags) = %d, want %d", got, want)
	}
	if got, want := unsafe.Sizeof(mmTime{}), uintptr(12); got != want {
		t.Fatalf("sizeof(MMTIME) = %d, want %d", got, want)
	}
	if got, want := unsafe.Offsetof(waveFormatEx{}.cbSize), uintptr(16); got != want {
		t.Fatalf("offsetof(WAVEFORMATEX.cbSize) = %d, want %d", got, want)
	}
}
