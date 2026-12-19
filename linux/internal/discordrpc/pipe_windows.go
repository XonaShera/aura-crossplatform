//go:build windows

package discordrpc

import (
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// openDiscordPipe opens a Discord Windows IPC named pipe.
//
// We use raw CreateFile (instead of os.OpenFile, which passes mode 0 and makes
// Go pass FILE_ATTRIBUTE_READONLY). The handle must be opened with
// FILE_FLAG_OVERLAPPED: on a synchronous pipe handle Windows serializes I/O,
// so a pending ReadFile in the reader goroutine blocks the SET_ACTIVITY
// WriteFile and Discord never receives an update. With FILE_FLAG_OVERLAPPED,
// os.NewFile attaches the handle to Go's runtime poller, making concurrent
// reads/writes truly asynchronous and letting os.File.Close cancel a pending
// read.
func openDiscordPipe(path string) (io.ReadWriteCloser, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var h windows.Handle
	for attempt := 0; attempt < 5; attempt++ {
		h, err = windows.CreateFile(
			name,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
			nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED,
			0,
		)
		if err == nil {
			break
		}
		if err != windows.ERROR_PIPE_BUSY {
			return nil, err
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("discordrpc: could not wrap pipe handle")
	}
	return f, nil
}
