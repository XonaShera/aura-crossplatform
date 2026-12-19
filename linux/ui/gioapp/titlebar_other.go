//go:build !windows

package gioapp

import (
	"github.com/adrbn/aura/linux/internal/appcore"

	"gioui.org/io/event"
)

type platformWindow struct{}

func (u *UI) handlePlatformEvent(e event.Event) bool { return false }

func (u *UI) syncTitleBar(snap appcore.Snapshot) {}
