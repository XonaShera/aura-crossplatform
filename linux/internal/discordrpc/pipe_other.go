//go:build !windows

package discordrpc

import (
	"errors"
	"io"
)

func openDiscordPipe(path string) (io.ReadWriteCloser, error) {
	return nil, errors.New("discordrpc: Windows named pipes are not available on this platform")
}
