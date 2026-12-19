package appcore

import (
	"context"
	"strings"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// --- Playlist pure state helpers ---

func upsertPlaylist(playlists []subsonic.Playlist, playlist subsonic.Playlist) []subsonic.Playlist {
	out := append([]subsonic.Playlist(nil), playlists...)
	if playlist.ID == "" {
		return out
	}
	for i := range out {
		if out[i].ID == playlist.ID {
			out[i] = playlist
			return out
		}
	}
	return append(out, playlist)
}

func removePlaylistByID(playlists []subsonic.Playlist, id string) []subsonic.Playlist {
	if id == "" {
		return playlists
	}
	out := make([]subsonic.Playlist, 0, len(playlists))
	for _, playlist := range playlists {
		if playlist.ID == id {
			continue
		}
		out = append(out, playlist)
	}
	return out
}

func patchPlaylistInList(playlists []subsonic.Playlist, id string, patch func(*subsonic.Playlist)) []subsonic.Playlist {
	if id == "" {
		return playlists
	}
	out := append([]subsonic.Playlist(nil), playlists...)
	for i := range out {
		if out[i].ID == id {
			patch(&out[i])
			break
		}
	}
	return out
}

func clonePlaylistWithSongs(playlist subsonic.PlaylistWithSongs) subsonic.PlaylistWithSongs {
	copied := playlist
	copied.Entries = append([]subsonic.Song(nil), playlist.Entries...)
	return copied
}

func removePlaylistEntries(entries []subsonic.Song, indexes []int) []subsonic.Song {
	remove := make(map[int]bool, len(indexes))
	for _, index := range indexes {
		if index >= 0 && index < len(entries) {
			remove[index] = true
		}
	}
	if len(remove) == 0 {
		return entries
	}
	out := make([]subsonic.Song, 0, len(entries)-len(remove))
	for i, entry := range entries {
		if !remove[i] {
			out = append(out, entry)
		}
	}
	return out
}

// --- Playlist history/detail helpers ---

func playlistDetailOpenLocked(a *App, id string) bool {
	if a.route.Name != "detail" || a.route.DetailKind != "playlist" {
		return false
	}
	if a.detail.ID == id {
		return true
	}
	return a.detail.Playlist != nil && a.detail.Playlist.ID == id
}

func playlistInHistoryLocked(a *App, id string) bool {
	if id == "" {
		return false
	}
	key := "playlist:" + id
	for i := range a.history {
		if a.history[i].key == key {
			return true
		}
	}
	return false
}

func (a *App) updatePlaylistHistoryLocked(id string, restore func()) {
	if id == "" {
		return
	}
	key := "playlist:" + id
	for i := range a.history {
		if a.history[i].key == key {
			a.history[i].restore = restore
		}
	}
}

func (a *App) applyPlaylistDetailLocked(playlist subsonic.PlaylistWithSongs) {
	copied := clonePlaylistWithSongs(playlist)
	if copied.ID == "" {
		copied.ID = a.detail.ID
	}
	if copied.ID == "" {
		return
	}
	if playlistDetailOpenLocked(a, copied.ID) {
		a.detailSeq++
		a.detail = DetailState{Kind: "playlist", ID: copied.ID, Playlist: &copied}
		if copied.Name != "" {
			a.route.Title = copied.Name
		}
		a.lastDetailReq = detailRequest{kind: "playlist", playlist: copied.Playlist}
	}
	restoreCopy := copied
	a.updatePlaylistHistoryLocked(copied.ID, func() {
		a.detailSeq++
		a.detailOrigin = "playlists"
		a.detail = DetailState{Kind: "playlist", ID: restoreCopy.ID, Playlist: &restoreCopy}
		a.route = RouteState{Name: "detail", Title: restoreCopy.Name, DetailKind: "playlist"}
	})
}

func (a *App) patchOpenPlaylistDetailLocked(id string, patch func(*subsonic.PlaylistWithSongs)) {
	if !playlistDetailOpenLocked(a, id) || a.detail.Playlist == nil {
		return
	}
	copied := clonePlaylistWithSongs(*a.detail.Playlist)
	copied.ID = id
	patch(&copied)
	a.applyPlaylistDetailLocked(copied)
}

func (a *App) markPlaylistDeletedLocked(id string) {
	if id == "" {
		return
	}
	if playlistDetailOpenLocked(a, id) {
		a.detailSeq++
		a.detail = DetailState{}
		a.route = RouteState{Name: "playlists", Title: "Playlists"}
	}
	if a.lastDetailReq.kind == "playlist" && a.lastDetailReq.playlist.ID == id {
		a.lastDetailReq = detailRequest{}
	}
	a.updatePlaylistHistoryLocked(id, func() {
		a.detailSeq++
		a.detail = DetailState{}
		a.route = RouteState{Name: "playlists", Title: "Playlists"}
	})
}

// --- Playlist mutations ---

type playlistRefreshOutcome struct {
	playlists    []subsonic.Playlist
	playlistsErr error
	detail       *subsonic.PlaylistWithSongs
	detailErr    error
}

func (a *App) refreshPlaylistState(ctx context.Context, client *subsonic.Client, targetID string) playlistRefreshOutcome {
	wantDetail := false
	if targetID != "" {
		a.mu.Lock()
		if a.client == client {
			wantDetail = playlistDetailOpenLocked(a, targetID) || playlistInHistoryLocked(a, targetID)
		}
		a.mu.Unlock()
	}
	var outcome playlistRefreshOutcome
	outcome.playlists, outcome.playlistsErr = client.GetPlaylists(ctx)
	if wantDetail {
		if detail, err := client.GetPlaylist(ctx, targetID); err != nil {
			outcome.detailErr = err
		} else {
			outcome.detail = &detail
		}
	}
	return outcome
}

// mutatePlaylist runs a playlist mutation without holding a.mu, then refreshes
// the playlist list and (when relevant) the open/historical playlist detail.
func (a *App) mutatePlaylist(
	targetID string,
	successNote string,
	failPrefix string,
	mutate func(context.Context, *subsonic.Client) (string, error),
	fallback func(*App, playlistRefreshOutcome),
) {
	a.mu.Lock()
	client := a.client
	if client == nil {
		a.setNoteLocked("Playlist error: not connected to a server")
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	resultID, err := mutate(ctx, client)
	if err != nil {
		a.mu.Lock()
		if a.client == client {
			a.setNoteLocked(failPrefix + ": " + err.Error())
		}
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	if a.client != client {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	if targetID == "" {
		targetID = resultID
	}
	outcome := a.refreshPlaylistState(ctx, client, targetID)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != client {
		return
	}
	if outcome.playlistsErr == nil {
		a.playlists = outcome.playlists
		a.playlistsLoaded = true
		a.playlistsError = ""
	}
	if outcome.detail != nil {
		a.applyPlaylistDetailLocked(*outcome.detail)
	}
	if fallback != nil {
		fallback(a, outcome)
	}
	a.setNoteLocked(successNote)
}

func (a *App) CreatePlaylist(name string, songIDs []string) {
	name = strings.TrimSpace(name)
	if name == "" {
		a.SetNote("Playlist name is required.")
		return
	}
	var created *subsonic.Playlist
	a.mutatePlaylist(
		"",
		"Playlist created.",
		"Could not create playlist",
		func(ctx context.Context, client *subsonic.Client) (string, error) {
			playlist, err := client.CreatePlaylist(ctx, name, songIDs, "")
			if err != nil {
				return "", err
			}
			created = playlist
			if playlist == nil {
				return "", nil
			}
			return playlist.ID, nil
		},
		func(a *App, outcome playlistRefreshOutcome) {
			if outcome.playlistsErr != nil && created != nil {
				a.playlists = upsertPlaylist(a.playlists, *created)
			}
		},
	)
}

func (a *App) RenamePlaylist(id, name string) {
	if id == "" {
		a.SetNote("Playlist is required.")
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		a.SetNote("Playlist name is required.")
		return
	}
	a.mutatePlaylist(
		id,
		"Playlist renamed.",
		"Could not rename playlist",
		func(ctx context.Context, client *subsonic.Client) (string, error) {
			return id, client.UpdatePlaylist(ctx, id, &name, nil, nil, nil, nil)
		},
		func(a *App, outcome playlistRefreshOutcome) {
			if outcome.playlistsErr != nil {
				a.playlists = patchPlaylistInList(a.playlists, id, func(pl *subsonic.Playlist) {
					pl.Name = name
				})
			}
			if outcome.detail == nil {
				a.patchOpenPlaylistDetailLocked(id, func(pl *subsonic.PlaylistWithSongs) {
					pl.Name = name
				})
			}
		},
	)
}

func (a *App) UpdatePlaylist(id string, name, comment *string, public *bool) {
	if id == "" {
		a.SetNote("Playlist is required.")
		return
	}
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		name = &trimmed
	}
	a.mutatePlaylist(
		id,
		"Playlist updated.",
		"Could not update playlist",
		func(ctx context.Context, client *subsonic.Client) (string, error) {
			return id, client.UpdatePlaylist(ctx, id, name, comment, public, nil, nil)
		},
		func(a *App, outcome playlistRefreshOutcome) {
			if outcome.playlistsErr != nil {
				a.playlists = patchPlaylistInList(a.playlists, id, func(pl *subsonic.Playlist) {
					if name != nil {
						pl.Name = *name
					}
					if comment != nil {
						pl.Comment = *comment
					}
					if public != nil {
						pl.Public = *public
					}
				})
			}
			if outcome.detail == nil {
				a.patchOpenPlaylistDetailLocked(id, func(pl *subsonic.PlaylistWithSongs) {
					if name != nil {
						pl.Name = *name
					}
					if comment != nil {
						pl.Comment = *comment
					}
					if public != nil {
						pl.Public = *public
					}
				})
			}
		},
	)
}

func (a *App) DeletePlaylist(id string) {
	if id == "" {
		a.SetNote("Playlist is required.")
		return
	}
	a.mutatePlaylist(
		id,
		"Playlist deleted.",
		"Could not delete playlist",
		func(ctx context.Context, client *subsonic.Client) (string, error) {
			return id, client.DeletePlaylist(ctx, id)
		},
		func(a *App, outcome playlistRefreshOutcome) {
			if outcome.playlistsErr != nil {
				a.playlists = removePlaylistByID(a.playlists, id)
			}
			a.markPlaylistDeletedLocked(id)
		},
	)
}

func (a *App) AddSongsToPlaylist(id string, songIDs []string) {
	if id == "" {
		a.SetNote("Playlist is required.")
		return
	}
	if len(songIDs) == 0 {
		return
	}
	a.mutatePlaylist(
		id,
		"Added songs to playlist.",
		"Could not add songs to playlist",
		func(ctx context.Context, client *subsonic.Client) (string, error) {
			return id, client.UpdatePlaylist(ctx, id, nil, nil, nil, songIDs, nil)
		},
		func(a *App, outcome playlistRefreshOutcome) {
			if outcome.playlistsErr != nil {
				a.playlists = patchPlaylistInList(a.playlists, id, func(pl *subsonic.Playlist) {
					pl.SongCount += len(songIDs)
				})
			}
		},
	)
}

func (a *App) RemovePlaylistIndexes(id string, indexes []int) {
	if id == "" {
		a.SetNote("Playlist is required.")
		return
	}
	if len(indexes) == 0 {
		return
	}
	a.mutatePlaylist(
		id,
		"Removed songs from playlist.",
		"Could not remove songs from playlist",
		func(ctx context.Context, client *subsonic.Client) (string, error) {
			return id, client.UpdatePlaylist(ctx, id, nil, nil, nil, nil, indexes)
		},
		func(a *App, outcome playlistRefreshOutcome) {
			if outcome.detail != nil {
				return
			}
			var removedDuration int
			var removedCount int
			if playlistDetailOpenLocked(a, id) && a.detail.Playlist != nil {
				before := clonePlaylistWithSongs(*a.detail.Playlist)
				after := removePlaylistEntries(before.Entries, indexes)
				removedCount = len(before.Entries) - len(after)
				removedIndexes := make(map[int]bool, len(indexes))
				for _, index := range indexes {
					if index >= 0 && index < len(before.Entries) {
						removedIndexes[index] = true
					}
				}
				for i, entry := range before.Entries {
					if removedIndexes[i] {
						removedDuration += entry.Duration
					}
				}
			}
			if outcome.playlistsErr != nil {
				a.playlists = patchPlaylistInList(a.playlists, id, func(pl *subsonic.Playlist) {
					pl.SongCount = max(0, pl.SongCount-removedCount)
					pl.Duration = max(0, pl.Duration-removedDuration)
				})
			}
			if removedCount > 0 || len(indexes) > 0 {
				a.patchOpenPlaylistDetailLocked(id, func(pl *subsonic.PlaylistWithSongs) {
					pl.Entries = removePlaylistEntries(pl.Entries, indexes)
					pl.SongCount = max(0, pl.SongCount-removedCount)
					pl.Duration = max(0, pl.Duration-removedDuration)
				})
			}
		},
	)
}

func (a *App) AddSongToPlaylist(id, songID string) {
	if songID == "" {
		return
	}
	a.AddSongsToPlaylist(id, []string{songID})
}
