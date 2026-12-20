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

func TestDisplayOrderCurrentFirst(t *testing.T) {
	tests := []struct {
		name string
		n    int
		pos  int
		want []int
	}{
		{name: "empty", n: 0, pos: 0, want: nil},
		{name: "first", n: 4, pos: 0, want: []int{0, 1, 2, 3}},
		{name: "middle", n: 4, pos: 1, want: []int{1, 2, 3, 0}},
		{name: "last", n: 4, pos: 3, want: []int{3, 0, 1, 2}},
		{name: "out of range", n: 3, pos: 9, want: []int{0, 1, 2}},
		{name: "negative", n: 3, pos: -1, want: []int{0, 1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DisplayOrder(tt.n, tt.pos)
			if len(got) != len(tt.want) {
				t.Fatalf("DisplayOrder(%d, %d) = %v, want %v", tt.n, tt.pos, got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("DisplayOrder(%d, %d) = %v, want %v", tt.n, tt.pos, got, tt.want)
				}
			}
		})
	}
}

func TestQueueDisplayOrderFollowsPlayback(t *testing.T) {
	q := NewQueue()
	q.SetQueue(testSongs(), 1, false)
	assertOrderIDs(t, q, []string{"b", "c", "d", "a"})

	// Ordered() and Position() keep their original meaning.
	ordered := q.Ordered()
	if ordered[1].ID != "b" || q.Position() != 1 {
		t.Fatalf("internal queue changed: pos=%d ordered=%v", q.Position(), ordered)
	}

	next, ok := q.Next()
	if !ok || next.ID != "c" {
		t.Fatalf("next = %q, %v", next.ID, ok)
	}
	assertOrderIDs(t, q, []string{"c", "d", "a", "b"})

	prev, ok := q.Previous()
	if !ok || prev.ID != "b" {
		t.Fatalf("previous = %q, %v", prev.ID, ok)
	}
	assertOrderIDs(t, q, []string{"b", "c", "d", "a"})

	q.SetShuffle(true)
	assertOrderIDs(t, q, firstCurrentThenRest(q))
	q.SetShuffle(false)
	assertOrderIDs(t, q, []string{"b", "c", "d", "a"})

	restored := NewQueue()
	restored.Restore(testSongs(), 2, false, RepeatOff)
	assertOrderIDs(t, restored, []string{"c", "d", "a", "b"})
}

func firstCurrentThenRest(q *Queue) []string {
	cur, _ := q.Current()
	ids := []string{cur.ID}
	for _, song := range q.Ordered() {
		if song.ID != cur.ID {
			ids = append(ids, song.ID)
		}
	}
	return ids
}

func assertOrderIDs(t *testing.T, q *Queue, want []string) {
	t.Helper()
	order := q.DisplayOrder()
	if len(order) != len(want) {
		t.Fatalf("display order size = %d, want %d", len(order), len(want))
	}
	ordered := q.Ordered()
	seen := make(map[int]bool, len(order))
	for i, idx := range order {
		if idx < 0 || idx >= len(ordered) {
			t.Fatalf("display index %d out of range", idx)
		}
		if seen[idx] {
			t.Fatalf("display order repeats index %d", idx)
		}
		seen[idx] = true
		if ordered[idx].ID != want[i] {
			t.Fatalf("display order[%d] = %q, want %q", i, ordered[idx].ID, want[i])
		}
	}
	if len(ordered) > 0 && order[0] != q.Position() {
		t.Fatalf("first display index = %d, current pos = %d", order[0], q.Position())
	}
}
