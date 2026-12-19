package appcore

import (
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestMadeForYouGeneratesMixesFromLibrary(t *testing.T) {
	a := newTestApp(t)
	a.mu.Lock()
	a.librarySongs = []subsonic.Song{
		{ID: "s1", Title: "Morning Light", Artist: "A", Genre: "Pop", PlayCount: 0},
		{ID: "s2", Title: "Deep Focus", Artist: "B", Genre: "Ambient", PlayCount: 12, Starred: "1"},
		{ID: "s3", Title: "Night Drive", Artist: "C", Genre: "Electronic", PlayCount: 3},
	}
	a.songsLoaded = true
	a.mu.Unlock()

	a.SelectRoute("made")
	snap := a.Snapshot()
	if snap.Route.Name != "made" {
		t.Fatalf("expected made route, got %q", snap.Route.Name)
	}
	if !snap.MixesReady || len(snap.Mixes) == 0 {
		t.Fatalf("expected generated mixes, ready=%v mixes=%d", snap.MixesReady, len(snap.Mixes))
	}
	for _, mix := range snap.Mixes {
		if mix.ID == "" || len(mix.Songs) == 0 {
			t.Fatalf("unexpected empty mix: %+v", mix)
		}
	}

	before := snap.Mixes[0].ID
	a.RegenerateMixes()
	after := a.Snapshot()
	if !after.MixesReady || len(after.Mixes) != len(snap.Mixes) {
		t.Fatalf("expected regenerated mixes, got %d", len(after.Mixes))
	}
	if after.Mixes[0].ID != before {
		t.Fatalf("expected stable mix order after regenerate")
	}
}
