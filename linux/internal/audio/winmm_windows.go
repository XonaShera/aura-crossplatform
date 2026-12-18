//go:build windows

package audio

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	waveMapper    = 0xFFFFFFFF
	waveFormatPCM = 1

	whdrDone     = 0x00000001
	whdrPrepared = 0x00000002

	timeBytes = 4

	mmsyserrNoError    = 0
	waverrStillPlaying = 33
	waverrUnprepared   = 34
)

// waveFormatEx matches WAVEFORMATEX from mmreg.h. The first 18 bytes are
// significant to WinMM; Go's 4-byte alignment pads the struct to 20 bytes,
// which is harmless because waveOutOpen only reads the 18-byte structure
// indicated by wFormatTag/cbSize.
type waveFormatEx struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	wBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

// waveHdr matches WAVEHDR from mmddk.h on both 386 and amd64. Pointer-sized
// fields naturally produce a 32-byte struct on 386 and a 48-byte struct on
// amd64.
type waveHdr struct {
	lpData          uintptr
	dwBufferLength  uint32
	dwBytesRecorded uint32
	dwUser          uintptr
	dwFlags         uint32
	dwLoops         uint32
	lpNext          uintptr
	reserved        uintptr
}

// mmTime matches MMTIME (12 bytes on Windows for both 386 and amd64).
type mmTime struct {
	wType uint32
	u     [8]byte
}

// Compile-time layout assertions.
var (
	_ [unsafe.Sizeof(waveHdr{}) - (16 + 4*unsafe.Sizeof(uintptr(0)))]byte
	_ [(16 + 4*unsafe.Sizeof(uintptr(0))) - unsafe.Sizeof(waveHdr{})]byte
	_ [unsafe.Offsetof(waveHdr{}.dwUser) - (unsafe.Sizeof(uintptr(0)) + 8)]byte
	_ [unsafe.Offsetof(waveHdr{}.dwFlags) - (2*unsafe.Sizeof(uintptr(0)) + 8)]byte
	_ [unsafe.Offsetof(waveFormatEx{}.nSamplesPerSec) - 4]byte
	_ [unsafe.Offsetof(waveFormatEx{}.wBlockAlign) - 12]byte
	_ [unsafe.Offsetof(waveFormatEx{}.cbSize) - 16]byte
	_ [unsafe.Sizeof(mmTime{}) - 12]byte
)

var (
	winmmDLL = windows.NewLazySystemDLL("winmm.dll")

	procWaveOutOpen            = winmmDLL.NewProc("waveOutOpen")
	procWaveOutClose           = winmmDLL.NewProc("waveOutClose")
	procWaveOutPrepareHeader   = winmmDLL.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepareHeader = winmmDLL.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite           = winmmDLL.NewProc("waveOutWrite")
	procWaveOutReset           = winmmDLL.NewProc("waveOutReset")
	procWaveOutPause           = winmmDLL.NewProc("waveOutPause")
	procWaveOutRestart         = winmmDLL.NewProc("waveOutRestart")
	procWaveOutGetPosition     = winmmDLL.NewProc("waveOutGetPosition")
)

var errDeviceClosed = errors.New("audio: waveOut device is closed")

func winmmErrorString(code uintptr) string {
	switch uint32(code) {
	case 0:
		return "no error"
	case 1:
		return "MMSYSERR_ERROR"
	case 2:
		return "MMSYSERR_BADDEVICEID"
	case 3:
		return "MMSYSERR_NOTENABLED"
	case 4:
		return "MMSYSERR_ALLOCATED"
	case 5:
		return "MMSYSERR_INVALIDHANDLE"
	case 6:
		return "MMSYSERR_NODRIVER (no audio output device)"
	case 7:
		return "MMSYSERR_NOMEM"
	case 8:
		return "MMSYSERR_NOTSUPPORTED"
	case 11:
		return "MMSYSERR_BADPARAMETER"
	case 32:
		return "WAVERR_BADFORMAT"
	case 33:
		return "WAVERR_STILLPLAYING"
	case 34:
		return "WAVERR_UNPREPARED"
	case 35:
		return "WAVERR_SYNC"
	default:
		return fmt.Sprintf("winmm error %d", code)
	}
}

type waveOutDevice struct {
	mu sync.Mutex

	hwo        uintptr
	sampleRate int
	blockAlign int

	bufs     [][]byte
	hdrs     []waveHdr
	prepared []bool
}

func newWaveOutDevice(sampleRate, numBufs, bufSize int) *waveOutDevice {
	d := &waveOutDevice{
		sampleRate: sampleRate,
		blockAlign: 4, // 16-bit stereo
		bufs:       make([][]byte, numBufs),
		hdrs:       make([]waveHdr, numBufs),
		prepared:   make([]bool, numBufs),
	}
	for i := range d.bufs {
		d.bufs[i] = make([]byte, bufSize)
	}
	return d
}

func (d *waveOutDevice) open() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hwo != 0 {
		return nil
	}
	if err := winmmDLL.Load(); err != nil {
		return fmt.Errorf("audio: winmm.dll unavailable: %w", err)
	}
	format := waveFormatEx{
		wFormatTag:      waveFormatPCM,
		nChannels:       2,
		nSamplesPerSec:  uint32(d.sampleRate),
		nAvgBytesPerSec: uint32(d.sampleRate * d.blockAlign),
		wBlockAlign:     uint16(d.blockAlign),
		wBitsPerSample:  16,
		cbSize:          0,
	}
	var hwo uintptr
	r, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&hwo)),
		uintptr(waveMapper),
		uintptr(unsafe.Pointer(&format)),
		0, // dwCallback
		0, // dwInstance
		0, // CALLBACK_NULL
	)
	runtime.KeepAlive(&format)
	runtime.KeepAlive(&hwo)
	if r != mmsyserrNoError {
		return fmt.Errorf("audio: waveOutOpen failed: %s", winmmErrorString(r))
	}
	if hwo == 0 {
		return errors.New("audio: waveOutOpen returned an empty handle")
	}
	d.hwo = hwo
	return nil
}

func (d *waveOutDevice) buffer(i int) []byte {
	return d.bufs[i]
}

func (d *waveOutDevice) unprepareLocked(i int) error {
	if !d.prepared[i] {
		return nil
	}
	h := &d.hdrs[i]
	deadline := time.Now().Add(200 * time.Millisecond)
	for {
		r, _, _ := procWaveOutUnprepareHeader.Call(
			d.hwo,
			uintptr(unsafe.Pointer(h)),
			uintptr(unsafe.Sizeof(waveHdr{})),
		)
		if r == mmsyserrNoError || r == waverrUnprepared {
			d.prepared[i] = false
			return nil
		}
		if r == waverrStillPlaying && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			continue
		}
		return fmt.Errorf("audio: waveOutUnprepareHeader failed: %s", winmmErrorString(r))
	}
}

// prepareWrite prepares buffer i for a fresh write of n bytes and submits it
// to the waveOut device.
func (d *waveOutDevice) prepareWrite(i, n int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hwo == 0 {
		return errDeviceClosed
	}
	if i < 0 || i >= len(d.hdrs) || i >= len(d.bufs) {
		return fmt.Errorf("audio: invalid buffer index %d", i)
	}
	if n <= 0 || n > len(d.bufs[i]) {
		return fmt.Errorf("audio: invalid buffer length %d", n)
	}
	if err := d.unprepareLocked(i); err != nil {
		return err
	}
	h := &d.hdrs[i]
	h.lpData = uintptr(unsafe.Pointer(&d.bufs[i][0]))
	h.dwBufferLength = uint32(n)
	h.dwBytesRecorded = 0
	h.dwUser = 0
	h.dwFlags = 0
	h.dwLoops = 0
	h.lpNext = 0
	h.reserved = 0
	r, _, _ := procWaveOutPrepareHeader.Call(
		d.hwo,
		uintptr(unsafe.Pointer(h)),
		uintptr(unsafe.Sizeof(waveHdr{})),
	)
	if r != mmsyserrNoError {
		return fmt.Errorf("audio: waveOutPrepareHeader failed: %s", winmmErrorString(r))
	}
	d.prepared[i] = true
	r, _, _ = procWaveOutWrite.Call(
		d.hwo,
		uintptr(unsafe.Pointer(h)),
		uintptr(unsafe.Sizeof(waveHdr{})),
	)
	runtime.KeepAlive(h)
	runtime.KeepAlive(d)
	if r != mmsyserrNoError {
		_ = d.unprepareLocked(i)
		return fmt.Errorf("audio: waveOutWrite failed: %s", winmmErrorString(r))
	}
	return nil
}

func (d *waveOutDevice) isDone(i int) bool {
	flags := atomic.LoadUint32(&d.hdrs[i].dwFlags)
	return flags&whdrDone != 0
}

// positionBytes returns the number of PCM bytes played by the device since it
// was opened. Queued but unplayed buffers are not included.
func (d *waveOutDevice) positionBytes() (uint32, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hwo == 0 {
		return 0, errDeviceClosed
	}
	var mm mmTime
	mm.wType = timeBytes
	r, _, _ := procWaveOutGetPosition.Call(
		d.hwo,
		uintptr(unsafe.Pointer(&mm)),
		uintptr(unsafe.Sizeof(mm)),
	)
	runtime.KeepAlive(&mm)
	if r != mmsyserrNoError {
		return 0, fmt.Errorf("audio: waveOutGetPosition failed: %s", winmmErrorString(r))
	}
	if mm.wType != timeBytes {
		return 0, errors.New("audio: waveOutGetPosition returned an unexpected time format")
	}
	return *(*uint32)(unsafe.Pointer(&mm.u[0])), nil
}

func (d *waveOutDevice) pause() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hwo != 0 {
		_, _, _ = procWaveOutPause.Call(d.hwo)
	}
}

func (d *waveOutDevice) restart() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hwo != 0 {
		_, _, _ = procWaveOutRestart.Call(d.hwo)
	}
}

func (d *waveOutDevice) shutdown() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hwo == 0 {
		return
	}
	_, _, _ = procWaveOutReset.Call(d.hwo)
	for i := range d.hdrs {
		_ = d.unprepareLocked(i)
	}
	runtime.KeepAlive(d.hdrs)
	runtime.KeepAlive(d.bufs)
	_, _, _ = procWaveOutClose.Call(d.hwo)
	d.hwo = 0
	d.bufs = nil
	d.hdrs = nil
	d.prepared = nil
}
