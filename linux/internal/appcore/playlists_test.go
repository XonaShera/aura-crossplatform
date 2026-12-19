package appcore

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

func TestPlaylistStateHelpers(t *testing.T) {
	list := []subsonic.Playlist{{ID: "p1", Name: "One"}, {ID: "p2", Name: "Two"}}
	list = upsertPlaylist(list, subsonic.Playlist{ID: "p2", Name: "Two updated"})
	if len(list) != 2 || list[1].Name != "Two updated" {
		t.Fatalf("upsert existing = %#v", list)
	}
	list = upsertPlaylist(list, subsonic.Playlist{ID: "p3", Name: "Three"})
	if len(list) != 3 || list[2].ID != "p3" {
		t.Fatalf("upsert new = %#v", list)
	}
	list = patchPlaylistInList(list, "p1", func(pl *subsonic.Playlist) { pl.Comment = "changed" })
	if list[0].Comment != "changed" {
		t.Fatalf("patch = %#v", list)
	}
	list = removePlaylistByID(list, "p2")
	if len(list) != 2 || list[0].ID != "p1" || list[1].ID != "p3" {
		t.Fatalf("remove = %#v", list)
	}

	entries := []subsonic.Song{{ID: "s1"}, {ID: "s2"}, {ID: "s3"}, {ID: "s4"}}
	entries = removePlaylistEntries(entries, []int{1, 3, 99})
	if ids := []string{entries[0].ID, entries[1].ID}; !reflect.DeepEqual(ids, []string{"s1", "s3"}) {
		t.Fatalf("entries = %#v", entries)
	}
}

func writeSubsonicOK(w http.ResponseWriter, payload map[string]any) {
	response := map[string]any{"status": "ok", "version": "1.16.1"}
	for k, v := range payload {
		response[k] = v
	}
	data, _ := json.Marshal(map[string]any{"subsonic-response": response})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func writeSubsonicError(w http.ResponseWriter, message string) {
	data, _ := json.Marshal(map[string]any{
		"subsonic-response": map[string]any{
			"status":  "failed",
			"version": "1.16.1",
			"error":   map[string]any{"code": 50, "message": message},
		},
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func TestPlaylistMutationsUpdateStateDetailAndHistory(t *testing.T) {
	a := newTestApp(t)

	var mu sync.Mutex
	playlists := []subsonic.Playlist{{
		ID: "p1", Name: "Old", SongCount: 1, Duration: 10,
	}}
	entries := map[string][]subsonic.Song{
		"p1": {{ID: "s1", Title: "S1", Duration: 10}},
	}
	nextID := 2

	findPlaylist := func(id string) int {
		for i := range playlists {
			if playlists[i].ID == id {
				return i
			}
		}
		return -1
	}
	recalc := func(id string) {
		i := findPlaylist(id)
		if i < 0 {
			return
		}
		duration := 0
		for _, song := range entries[id] {
			duration += song.Duration
		}
		playlists[i].SongCount = len(entries[id])
		playlists[i].Duration = duration
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		q := r.URL.Query()
		switch {
		case strings.HasSuffix(path, "/rest/getPlaylists"):
			mu.Lock()
			list := append([]subsonic.Playlist(nil), playlists...)
			mu.Unlock()
			writeSubsonicOK(w, map[string]any{
				"playlists": map[string]any{"playlist": list},
			})
		case strings.HasSuffix(path, "/rest/getPlaylist"):
			id := q.Get("id")
			mu.Lock()
			i := findPlaylist(id)
			var detail subsonic.PlaylistWithSongs
			if i >= 0 {
				detail = subsonic.PlaylistWithSongs{
					Playlist: playlists[i],
					Entries:  append([]subsonic.Song(nil), entries[id]...),
				}
			}
			mu.Unlock()
			writeSubsonicOK(w, map[string]any{"playlist": detail})
		case strings.HasSuffix(path, "/rest/createPlaylist"):
			mu.Lock()
			id := fmt.Sprintf("p%d", nextID)
			nextID++
			var songs []subsonic.Song
			for _, songID := range q["songId"] {
				songs = append(songs, subsonic.Song{ID: songID, Title: "Song " + songID, Duration: 10})
			}
			entries[id] = songs
			playlist := subsonic.Playlist{ID: id, Name: q.Get("name"), SongCount: len(songs), Duration: len(songs) * 10}
			playlists = append(playlists, playlist)
			mu.Unlock()
			writeSubsonicOK(w, map[string]any{"playlist": playlist})
		case strings.HasSuffix(path, "/rest/updatePlaylist"):
			// The network call must not happen while App.mu is held.
			done := make(chan struct{})
			go func() {
				a.Snapshot()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Error("Snapshot blocked during updatePlaylist network call")
			}
			id := q.Get("playlistId")
			mu.Lock()
			i := findPlaylist(id)
			if i < 0 {
				mu.Unlock()
				writeSubsonicError(w, "playlist not found")
				return
			}
			if q.Has("name") {
				playlists[i].Name = q.Get("name")
			}
			if q.Has("comment") {
				playlists[i].Comment = q.Get("comment")
			}
			if q.Has("public") {
				playlists[i].Public = q.Get("public") == "true"
			}
			for _, songID := range q["songIdToAdd"] {
				entries[id] = append(entries[id], subsonic.Song{ID: songID, Title: "Song " + songID, Duration: 10})
			}
			if len(q["songIndexToRemove"]) > 0 {
				remove := map[int]bool{}
				for _, raw := range q["songIndexToRemove"] {
					var index int
					_, _ = fmt.Sscanf(raw, "%d", &index)
					remove[index] = true
				}
				var kept []subsonic.Song
				for idx, song := range entries[id] {
					if !remove[idx] {
						kept = append(kept, song)
					}
				}
				entries[id] = kept
			}
			recalc(id)
			mu.Unlock()
			writeSubsonicOK(w, map[string]any{})
		case strings.HasSuffix(path, "/rest/deletePlaylist"):
			id := q.Get("id")
			mu.Lock()
			if i := findPlaylist(id); i >= 0 {
				playlists = append(playlists[:i], playlists[i+1:]...)
			}
			delete(entries, id)
			mu.Unlock()
			writeSubsonicOK(w, map[string]any{})
		default:
			t.Errorf("unexpected path %s", path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	initialDetail := subsonic.PlaylistWithSongs{
		Playlist: subsonic.Playlist{ID: "p1", Name: "Old", SongCount: 1, Duration: 10},
		Entries:  []subsonic.Song{{ID: "s1", Title: "S1", Duration: 10}},
	}
	a.mu.Lock()
	a.client = subsonic.NewClient(subsonic.Server{URL: srv.URL, Username: "demo", Password: "secret"})
	a.connected = true
	a.playlists = []subsonic.Playlist{{ID: "p1", Name: "Old", SongCount: 1, Duration: 10}}
	a.playlistsLoaded = true
	a.route = RouteState{Name: "detail", Title: "Old", DetailKind: "playlist"}
	a.detail = DetailState{Kind: "playlist", ID: "p1", Playlist: &initialDetail}
	a.lastDetailReq = detailRequest{kind: "playlist", playlist: initialDetail.Playlist}
	a.history = []historyEntry{{
		key: "playlist:p1",
		restore: func() {
			a.route = RouteState{Name: "detail", Title: "Old", DetailKind: "playlist"}
		},
	}}
	a.historyIndex = 0
	a.mu.Unlock()

	a.RenamePlaylist("p1", "New")
	snap := a.Snapshot()
	if snap.Note != "Playlist renamed." {
		t.Fatalf("rename note = %q", snap.Note)
	}
	if len(snap.Playlists) != 1 || snap.Playlists[0].Name != "New" {
		t.Fatalf("playlists after rename = %#v", snap.Playlists)
	}
	if snap.Detail.Playlist == nil || snap.Detail.Playlist.Name != "New" || snap.Route.Title != "New" {
		t.Fatalf("detail after rename = %#v route=%#v", snap.Detail, snap.Route)
	}
	a.mu.Lock()
	a.history[0].restore()
	restoredName := a.detail.Playlist.Name
	restoredTitle := a.route.Title
	a.mu.Unlock()
	if restoredName != "New" || restoredTitle != "New" {
		t.Fatalf("history restore after rename = %q / %q", restoredName, restoredTitle)
	}

	a.AddSongsToPlaylist("p1", []string{"s2", "s3"})
	snap = a.Snapshot()
	if snap.Note != "Added songs to playlist." {
		t.Fatalf("add songs note = %q", snap.Note)
	}
	if snap.Detail.Playlist == nil || len(snap.Detail.Playlist.Entries) != 3 || snap.Playlists[0].SongCount != 3 {
		t.Fatalf("after add songs detail=%#v playlists=%#v", snap.Detail.Playlist, snap.Playlists)
	}

	a.RemovePlaylistIndexes("p1", []int{0})
	snap = a.Snapshot()
	if snap.Note != "Removed songs from playlist." {
		t.Fatalf("remove indexes note = %q", snap.Note)
	}
	if snap.Detail.Playlist == nil || len(snap.Detail.Playlist.Entries) != 2 {
		t.Fatalf("after remove detail = %#v", snap.Detail.Playlist)
	}
	if ids := []string{snap.Detail.Playlist.Entries[0].ID, snap.Detail.Playlist.Entries[1].ID}; !reflect.DeepEqual(ids, []string{"s2", "s3"}) {
		t.Fatalf("entries after remove = %v", ids)
	}

	a.AddSongToPlaylist("p1", "s4")
	snap = a.Snapshot()
	if snap.Detail.Playlist == nil || len(snap.Detail.Playlist.Entries) != 3 ||
		snap.Detail.Playlist.Entries[2].ID != "s4" {
		t.Fatalf("after add song detail = %#v", snap.Detail.Playlist)
	}

	finalName := "Final"
	comment := "A comment"
	public := true
	a.UpdatePlaylist("p1", &finalName, &comment, &public)
	snap = a.Snapshot()
	if snap.Note != "Playlist updated." {
		t.Fatalf("update note = %q", snap.Note)
	}
	if snap.Detail.Playlist == nil || snap.Detail.Playlist.Name != "Final" ||
		snap.Detail.Playlist.Comment != "A comment" || !snap.Detail.Playlist.Public ||
		snap.Route.Title != "Final" {
		t.Fatalf("detail after update = %#v route=%#v", snap.Detail.Playlist, snap.Route)
	}

	a.CreatePlaylist("Created", []string{"s1"})
	snap = a.Snapshot()
	if snap.Note != "Playlist created." {
		t.Fatalf("create note = %q", snap.Note)
	}
	if len(snap.Playlists) != 2 || snap.Playlists[1].ID != "p2" || snap.Playlists[1].Name != "Created" {
		t.Fatalf("playlists after create = %#v", snap.Playlists)
	}

	a.DeletePlaylist("p1")
	snap = a.Snapshot()
	if snap.Note != "Playlist deleted." {
		t.Fatalf("delete note = %q", snap.Note)
	}
	if len(snap.Playlists) != 1 || snap.Playlists[0].ID != "p2" {
		t.Fatalf("playlists after delete = %#v", snap.Playlists)
	}
	if snap.Detail.Playlist != nil || snap.Route.Name != "playlists" {
		t.Fatalf("detail after deleting open playlist = %#v route=%#v", snap.Detail, snap.Route)
	}
	a.mu.Lock()
	a.history[0].restore()
	restoredRoute := a.route.Name
	restoredDetail := a.detail.Playlist
	a.mu.Unlock()
	if restoredRoute != "playlists" || restoredDetail != nil {
		t.Fatalf("history restore after delete route=%q detail=%#v", restoredRoute, restoredDetail)
	}
}

func TestPlaylistMutationErrorKeepsState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSubsonicError(w, "permission denied")
	}))
	defer srv.Close()

	a := newTestApp(t)
	detail := subsonic.PlaylistWithSongs{
		Playlist: subsonic.Playlist{ID: "p1", Name: "Old"},
		Entries:  []subsonic.Song{{ID: "s1"}},
	}
	a.mu.Lock()
	a.client = subsonic.NewClient(subsonic.Server{URL: srv.URL, Username: "demo", Password: "secret"})
	a.playlists = []subsonic.Playlist{{ID: "p1", Name: "Old"}}
	a.playlistsLoaded = true
	a.route = RouteState{Name: "detail", Title: "Old", DetailKind: "playlist"}
	a.detail = DetailState{Kind: "playlist", ID: "p1", Playlist: &detail}
	a.mu.Unlock()

	a.RenamePlaylist("p1", "Nope")
	snap := a.Snapshot()
	if !strings.Contains(snap.Note, "Could not rename playlist") || !strings.Contains(snap.Note, "permission denied") {
		t.Fatalf("error note = %q", snap.Note)
	}
	if len(snap.Playlists) != 1 || snap.Playlists[0].Name != "Old" {
		t.Fatalf("playlists mutated on error = %#v", snap.Playlists)
	}
	if snap.Detail.Playlist == nil || snap.Detail.Playlist.Name != "Old" {
		t.Fatalf("detail mutated on error = %#v", snap.Detail.Playlist)
	}
}
