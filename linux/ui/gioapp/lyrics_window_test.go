package gioapp

import "testing"

func TestSyncedLyricsWindowShowsFiveLines(t *testing.T) {
	const active = 3
	for i, wantVisible := range map[int]bool{
		0: false,
		1: true, // two before
		2: true, // one before
		3: true, // active
		4: true, // one after
		5: true, // two after
		6: false,
	} {
		op := lyricOpacityAt(active, i)
		if wantVisible && op <= 0.01 {
			t.Fatalf("line %d opacity = %v, want visible", i, op)
		}
		if !wantVisible && op != 0 {
			t.Fatalf("line %d opacity = %v, want hidden", i, op)
		}
	}
	if got := lyricOpacityAt(active, active); got != 1 {
		t.Fatalf("active line opacity = %v, want 1", got)
	}
	if lyricOpacityAt(active, active-1) <= lyricOpacityAt(active, active-2) {
		t.Fatal("nearby line should be more opaque than a line two steps away")
	}
}
