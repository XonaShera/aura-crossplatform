package appcore

import (
	"fmt"
	"runtime/debug"
)

// PanicReporter is installed by the UI layer to surface panics that happen in
// appcore background goroutines (where the normal UI panic recover would not
// see them). It is optional.
var PanicReporter func(error, []byte)

func reportBackgroundPanic(where string, r any) {
	err := fmt.Errorf("%s panic: %v", where, r)
	if PanicReporter != nil {
		PanicReporter(err, debug.Stack())
	}
}
