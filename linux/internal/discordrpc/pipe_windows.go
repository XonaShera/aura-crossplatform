//go:build windows

package discordrpc

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// openDiscordPipe opens a Discord IPC named pipe.
//
// Discord's Windows pipes are opened with overlapped I/O so the runtime poller
// can cancel a pending read when the client closes. Some Discord builds create
// the pipe in message mode; switch our handle to byte read mode so the 8-byte
// header and the payload can be read in separate ReadFile calls.
func openDiscordPipe(path string) (io.ReadWriteCloser, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED,
		0,
	)
	if err != nil {
		return nil, err
	}
	mode := uint32(windows.PIPE_READMODE_BYTE)
	_ = windows.SetNamedPipeHandleState(h, &mode, nil, nil)
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("discordrpc: could not wrap pipe handle")
	}
	return f, nil
}
