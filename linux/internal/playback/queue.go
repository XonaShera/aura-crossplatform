package playback

import (
	"math/rand"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

type Queue struct {
	songs   []subsonic.Song
	order   []int
	pos     int
	shuffle bool
	repeat  RepeatMode
	rand    *rand.Rand
}

func NewQueue() *Queue {
	return &Queue{rand: rand.New(rand.NewSource(1))}
}

func (q *Queue) SetQueue(songs []subsonic.Song, start int, shuffle bool) {
	q.songs = append([]subsonic.Song(nil), songs...)
	n := len(q.songs)
	q.order = make([]int, n)
	for i := range q.order {
		q.order[i] = i
	}
	if n == 0 {
		q.pos = 0
		q.shuffle = shuffle
		return
	}
	if start < 0 || start >= n {
		start = 0
	}
	q.shuffle = shuffle
	if shuffle {
		q.order = q.rand.Perm(n)
		for i, idx := range q.order {
			if idx == start {
				q.order[0], q.order[i] = q.order[i], q.order[0]
				break
			}
		}
		q.pos = 0
	} else {
		q.pos = start
	}
}

func (q *Queue) Len() int {
	return len(q.order)
}

func (q *Queue) Position() int {
	return q.pos
}

func (q *Queue) Current() (subsonic.Song, bool) {
	if len(q.order) == 0 || q.pos < 0 || q.pos >= len(q.order) {
		return subsonic.Song{}, false
	}
	return q.songs[q.order[q.pos]], true
}

func (q *Queue) PeekAutoNext() (subsonic.Song, bool) {
	if len(q.order) == 0 {
		return subsonic.Song{}, false
	}
	if q.repeat == RepeatOne {
		return q.Current()
	}
	if q.pos+1 < len(q.order) {
		return q.songs[q.order[q.pos+1]], true
	}
	if q.repeat == RepeatAll {
		return q.songs[q.order[0]], true
	}
	return subsonic.Song{}, false
}

func (q *Queue) Restore(songs []subsonic.Song, pos int, shuffle bool, repeat RepeatMode) {
	q.songs = append([]subsonic.Song(nil), songs...)
	n := len(q.songs)
	q.order = make([]int, n)
	for i := range q.order {
		q.order[i] = i
	}
	if n == 0 {
		q.pos = 0
	} else if pos < 0 || pos >= n {
		q.pos = 0
	} else {
		q.pos = pos
	}
	q.shuffle = shuffle
	q.repeat = repeat
}

func (q *Queue) advance(auto bool) (subsonic.Song, bool) {
	if len(q.order) == 0 {
		return subsonic.Song{}, false
	}
	if auto && q.repeat == RepeatOne {
		return q.Current()
	}
	if q.pos+1 < len(q.order) {
		q.pos++
		return q.Current()
	}
	if q.repeat == RepeatAll {
		q.pos = 0
		return q.Current()
	}
	return subsonic.Song{}, false
}

func (q *Queue) Next() (subsonic.Song, bool) {
	return q.advance(false)
}

func (q *Queue) AutoNext() (subsonic.Song, bool) {
	return q.advance(true)
}

func (q *Queue) Previous() (subsonic.Song, bool) {
	if len(q.order) == 0 {
		return subsonic.Song{}, false
	}
	if q.pos > 0 {
		q.pos--
		return q.Current()
	}
	if q.repeat == RepeatAll {
		q.pos = len(q.order) - 1
		return q.Current()
	}
	return subsonic.Song{}, false
}

func (q *Queue) SetRepeat(mode RepeatMode) {
	q.repeat = mode
}

func (q *Queue) Repeat() RepeatMode {
	return q.repeat
}

func (q *Queue) Shuffle() bool {
	return q.shuffle
}

func (q *Queue) SetShuffle(on bool) {
	if on == q.shuffle {
		return
	}
	curIdx := -1
	if len(q.order) > 0 {
		curIdx = q.order[q.pos]
	}
	if on {
		n := len(q.order)
		order := q.rand.Perm(n)
		if curIdx >= 0 {
			for i, idx := range order {
				if idx == curIdx {
					order[0], order[i] = order[i], order[0]
					break
				}
			}
		}
		q.order = order
		q.pos = 0
		q.shuffle = true
		return
	}
	q.shuffle = false
	n := len(q.songs)
	q.order = make([]int, n)
	for i := range q.order {
		q.order[i] = i
	}
	if curIdx >= 0 {
		for i, idx := range q.order {
			if idx == curIdx {
				q.pos = i
				break
			}
		}
	} else {
		q.pos = 0
	}
}

func (q *Queue) PlayAt(pos int) (subsonic.Song, bool) {
	if pos < 0 || pos >= len(q.order) {
		return subsonic.Song{}, false
	}
	q.pos = pos
	return q.Current()
}

func (q *Queue) Append(song subsonic.Song) {
	idx := len(q.songs)
	q.songs = append(q.songs, song)
	q.order = append(q.order, idx)
}

func (q *Queue) InsertNext(song subsonic.Song) {
	idx := len(q.songs)
	q.songs = append(q.songs, song)
	if len(q.order) == 0 {
		q.order = append(q.order, idx)
		q.pos = 0
		return
	}
	at := q.pos + 1
	q.order = append(q.order, 0)
	copy(q.order[at+1:], q.order[at:])
	q.order[at] = idx
}

func (q *Queue) RemoveAt(pos int) {
	if pos < 0 || pos >= len(q.order) {
		return
	}
	q.order = append(q.order[:pos], q.order[pos+1:]...)
	if q.pos >= len(q.order) {
		q.pos = len(q.order) - 1
	}
	if q.pos < 0 {
		q.pos = 0
	}
}

func (q *Queue) Ordered() []subsonic.Song {
	out := make([]subsonic.Song, 0, len(q.order))
	for _, idx := range q.order {
		out = append(out, q.songs[idx])
	}
	return out
}

// DisplayOrder returns positions into Ordered() in the order the queue pane
// shows them: the current track first, then the upcoming tracks in queue order,
// then the tracks already played. The result is always a permutation of
// 0..n-1 (empty when n <= 0), so every track in the queue stays reachable.
// An out-of-range pos falls back to the start of the queue.
func DisplayOrder(n, pos int) []int {
	if n <= 0 {
		return nil
	}
	if pos < 0 || pos >= n {
		pos = 0
	}
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, (pos+i)%n)
	}
	return out
}

// DisplayOrder is DisplayOrder for the queue's current position.
func (q *Queue) DisplayOrder() []int {
	return DisplayOrder(len(q.order), q.pos)
}
