//go:build windows

package gioapp

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func logPath() string {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "aura", "aura.log")
}

// logError writes to stderr (if attached) and appends to a log file under
// %LocalAppData%\aura so failures are diagnosable in the GUI-subsystem build.
func logError(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprint(os.Stderr, msg)
	path := logPath()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s", time.Now().Format(time.RFC3339), msg)
}
