package gioapp

import (
	"errors"
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/updater"
)

func TestUpdateEventFlow(t *testing.T) {
	u := &UI{update: newUpdateUIState()}
	rel := &updater.Release{Version: "0.3.0", Asset: updater.Asset{Name: "aura.exe", URL: "https://example.test/aura.exe"}}
	u.update.events <- updateEvent{kind: updateEventFound, release: rel}
	u.pollUpdateEvents()
	if !u.update.modalOpen || u.update.release == nil || u.update.release.Version != "0.3.0" {
		t.Fatalf("found event did not open modal: %+v", u.update)
	}
	u.update.downloading = true
	u.update.events <- updateEvent{kind: updateEventProgress, percent: 42}
	u.pollUpdateEvents()
	if u.update.progress != 42 {
		t.Fatalf("progress = %d, want 42", u.update.progress)
	}
	u.update.events <- updateEvent{kind: updateEventFailed, err: errors.New("network down")}
	u.pollUpdateEvents()
	if u.update.downloading || u.update.errMsg != "network down" {
		t.Fatalf("failed event state = %+v", u.update)
	}
	u.update.events <- updateEvent{kind: updateEventInstalled}
	u.pollUpdateEvents()
	if !u.update.quitRequested {
		t.Fatal("installed event should request app exit")
	}
}
