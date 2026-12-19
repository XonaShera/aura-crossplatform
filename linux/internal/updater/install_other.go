//go:build !windows

package updater

import (
	"context"
	"errors"
	"net/http"
)

func Supported() bool { return false }

func Install(ctx context.Context, client *http.Client, rel Release, progress func(done, total int64)) error {
	return errors.New("updater: Windows updater is not available on this platform")
}
