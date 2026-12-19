package playback

import (
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func testSongs() []subsonic.Song {
	return []subsonic.Song{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}
}

func TestQueueNextPrevious(t *testing.T) {
	q := NewQueue()
	q.SetQueue(testSongs(), 1, false)
	cur, ok := q.Current()
	if !ok || cur.ID != "b" {
		t.Fatalf("current = %q, %v", cur.ID, ok)
	}
	cur, ok = q.Next()
	if !ok || cur.ID != "c" {
		t.Fatalf("next = %q, %v", cur.ID, ok)
	}
	cur, ok = q.Previous()
	if !ok || cur.ID != "b" {
		t.Fatalf("previous = %q, %v", cur.ID, ok)
	}
}

func TestRepeatOneOnlyForAutoNext(t *testing.T) {
	q := NewQueue()
	q.SetQueue(testSongs(), 1, false)
	q.SetRepeat(RepeatOne)
	cur, ok := q.Current()
	if !ok || cur.ID != "b" {
		t.Fatal("unexpected current")
	}
	cur, ok = q.AutoNext()
	if !ok || cur.ID != "b" {
		t.Fatalf("auto next with repeat-one = %q", cur.ID)
	}
	cur, ok = q.Next()
	if !ok || cur.ID != "c" {
		t.Fatalf("manual next = %q", cur.ID)
	}
}

func TestRepeatAllWraps(t *testing.T) {
	q := NewQueue()
	q.SetQueue(testSongs(), 3, false)
	q.SetRepeat(RepeatAll)
	cur, ok := q.Next()
	if !ok || cur.ID != "a" {
		t.Fatalf("wrapped = %q", cur.ID)
	}
}
