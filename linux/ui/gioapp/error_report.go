package gioapp

import (
	"fmt"
	"runtime/debug"
)

// reportFatal logs a fatal error with its stack trace and surfaces it to the
// user. On Windows the message box is the only channel when running without a
// console; on Linux it goes to stderr and the log file.
func reportFatal(err error, stack []byte) {
	if err == nil {
		return
	}
	msg := err.Error()
	if len(stack) > 0 {
		logError("aura fatal: %s\n%s\n", msg, stack)
	} else {
		logError("aura fatal: %s\n", msg)
	}
	detail := msg
	if path := logPath(); path != "" {
		detail += "\n\nLog file: " + path
	}
	showFatalDialog(appDisplayName+" error", detail)
}

type framePanic struct {
	err   error
	stack []byte
}

func (p *framePanic) Error() string { return p.err.Error() }

// safeFrame turns a panic inside the immediate-mode UI into an error instead
// of terminating the process silently.
func (u *UI) safeFrame(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &framePanic{err: fmt.Errorf("interface panic: %v", r), stack: debug.Stack()}
		}
	}()
	return fn()
}
