package appcore

import (
	"context"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/downloads"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// --- Album and artist context-menu actions ---

func (a *App) loadAlbumSongs(albumID string) ([]subsonic.Song, error) {
	a.mu.Lock()
	client := a.client
	a.mu.Unlock()
	if client == nil || albumID == "" {
		return nil, errNotConnected
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	detail, err := client.GetAlbum(ctx, albumID)
	if err != nil {
		return nil, err
	}
	return detail.Songs, nil
}

func (a *App) PlayAlbumShuffleByID(id string) {
	a.mu.Lock()
	if a.client != nil && id != "" {
		a.clearQueueLocked()
	}
	a.mu.Unlock()
	go func() {
		songs, err := a.loadAlbumSongs(id)
		if err != nil {
			a.SetNote("Playback error: " + err.Error())
			return
		}
		if len(songs) == 0 {
			a.SetNote("This album has no songs.")
			return
		}
		a.PlayList(songs, 0, true)
	}()
}

// PlayFavorites queues and plays all favorited songs along with every track
// from favorited albums (deduplicated by song ID). It respects local favorite
// overrides and falls back to cached library songs if an album fetch fails.
func (a *App) PlayFavorites(shuffle bool) {
	a.mu.Lock()
	rawSongs := append([]subsonic.Song(nil), a.libraryStarred.Songs...)
	rawAlbums := append([]subsonic.Album(nil), a.libraryStarred.Albums...)
	libSongs := append([]subsonic.Song(nil), a.librarySongs...)
	favOverrides := make(map[string]bool, len(a.favOverrides))
	for k, v := range a.favOverrides {
		favOverrides[k] = v
	}
	albumOverrides := make(map[string]bool, len(a.albumFavOverrides))
	for k, v := range a.albumFavOverrides {
		albumOverrides[k] = v
	}
	client := a.client
	a.mu.Unlock()

	var favSongs []subsonic.Song
	for _, s := range rawSongs {
		if v, ok := favOverrides[s.ID]; ok && !v {
			continue
		}
		favSongs = append(favSongs, s)
	}
	var favAlbums []subsonic.Album
	for _, al := range rawAlbums {
		if al.ID == "" {
			continue
		}
		if v, ok := albumOverrides[al.ID]; ok && !v {
			continue
		}
		favAlbums = append(favAlbums, al)
	}

	if len(favAlbums) == 0 || client == nil {
		var albumSongs [][]subsonic.Song
		for _, al := range favAlbums {
			albumSongs = append(albumSongs, songsForAlbumID(libSongs, al.ID))
		}
		combined := combineFavoriteSongs(favSongs, albumSongs)
		a.playFavoritesList(combined, shuffle)
		return
	}

	// Load favorited album track lists concurrently with a small worker pool so
	// large Favorites tabs start quickly without hammering the server.
	a.mu.Lock()
	a.clearQueueLocked()
	a.mu.Unlock()
	go func() {
		albumSongs := make([][]subsonic.Song, len(favAlbums))
		workers := min(4, len(favAlbums))
		jobs := make(chan int, len(favAlbums))
		for i := range favAlbums {
			jobs <- i
		}
		close(jobs)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					id := favAlbums[idx].ID
					songs, err := a.loadAlbumSongs(id)
					if err != nil || len(songs) == 0 {
						songs = songsForAlbumID(libSongs, id)
					}
					albumSongs[idx] = songs
				}
			}()
		}
		wg.Wait()
		combined := combineFavoriteSongs(favSongs, albumSongs)
		a.playFavoritesList(combined, shuffle)
	}()
}

func (a *App) playFavoritesList(combined []subsonic.Song, shuffle bool) {
	if len(combined) == 0 {
		a.SetNote("No favorites to play.")
		return
	}
	if shuffle && len(combined) > 1 {
		// Pre-shuffle with math/rand/v2 so the opening track is chosen randomly
		// across both favorited songs and favorited albums instead of pinning
		// combined[0] at the front of the queue (SetQueue always keeps start first).
		rand.Shuffle(len(combined), func(i, j int) {
			combined[i], combined[j] = combined[j], combined[i]
		})
	}
	a.PlayList(combined, 0, shuffle)
}

func songsForAlbumID(libSongs []subsonic.Song, albumID string) []subsonic.Song {
	if albumID == "" {
		return nil
	}
	var out []subsonic.Song
	for _, s := range libSongs {
		if s.AlbumID == albumID {
			out = append(out, s)
		}
	}
	return out
}

func combineFavoriteSongs(favSongs []subsonic.Song, albumSongs [][]subsonic.Song) []subsonic.Song {
	seen := make(map[string]bool, len(favSongs))
	var out []subsonic.Song
	add := func(s subsonic.Song) {
		if s.ID != "" {
			if seen[s.ID] {
				return
			}
			seen[s.ID] = true
		}
		out = append(out, s)
	}
	for _, s := range favSongs {
		add(s)
	}
	for _, list := range albumSongs {
		for _, s := range list {
			add(s)
		}
	}
	return out
}

func (a *App) QueueAlbumByID(id string, next bool) {
	go func() {
		songs, err := a.loadAlbumSongs(id)
		if err != nil {
			a.SetNote("Could not add album to queue: " + err.Error())
			return
		}
		if len(songs) == 0 {
			a.SetNote("This album has no songs.")
			return
		}
		a.queueSongs(songs, next)
	}()
}

func (a *App) queueSongs(songs []subsonic.Song, next bool) {
	if len(songs) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if next {
		if a.currentSong == nil {
			a.playListLocked(songs, 0, false)
			return
		}
		for i := len(songs) - 1; i >= 0; i-- {
			a.queue.InsertNext(songs[i])
		}
	} else {
		if a.currentSong == nil && a.queue.Len() == 0 {
			a.playListLocked(songs, 0, false)
			return
		}
		for _, song := range songs {
			a.queue.Append(song)
		}
	}
	a.refreshQueueLocked()
	a.persistPlaybackStateLocked()
	a.setNoteLocked("Added " + itoa(len(songs)) + " songs to queue")
}

func (a *App) StartAlbumRadio(album subsonic.Album) {
	go func() {
		songs, err := a.loadAlbumSongs(album.ID)
		if err != nil {
			a.SetNote("Could not start radio: " + err.Error())
			return
		}
		if len(songs) == 0 {
			a.SetNote("This album has no songs.")
			return
		}
		a.mu.Lock()
		client := a.client
		a.mu.Unlock()
		seed := songs[rand.IntN(len(songs))]
		pool := []subsonic.Song{seed}
		seen := map[string]bool{}
		if seed.ID != "" {
			seen[seed.ID] = true
		}
		// Seed similar songs from up to three album tracks for variety.
		order := rand.Perm(len(songs))
		seeds := 0
		for _, idx := range order {
			if seeds >= 3 || client == nil {
				break
			}
			seeds++
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			similar, similarErr := client.GetSimilarSongs2(ctx, songs[idx].ID, 20)
			cancel()
			if similarErr != nil {
				continue
			}
			for _, s := range similar {
				if s.ID != "" && seen[s.ID] {
					continue
				}
				if s.ID != "" {
					seen[s.ID] = true
				}
				pool = append(pool, s)
			}
		}
		// Keep the rest of the album in the mix when the server has few similar songs.
		if len(pool) < 2 {
			for _, s := range songs {
				if s.ID != "" && seen[s.ID] {
					continue
				}
				if s.ID != "" {
					seen[s.ID] = true
				}
				pool = append(pool, s)
			}
		}
		if len(pool) > 60 {
			pool = pool[:60]
		}
		a.mu.Lock()
		a.playListLocked(pool, 0, false)
		a.mu.Unlock()
	}()
}

func (a *App) loadArtistSongs(artist subsonic.Artist) ([]subsonic.Song, error) {
	a.mu.Lock()
	client := a.client
	a.mu.Unlock()
	if client == nil {
		return nil, errNotConnected
	}
	name := strings.TrimSpace(artist.Name)
	if name == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := client.Search3(ctx, name, 0, 0, 50)
	if err != nil {
		return nil, err
	}
	songs := make([]subsonic.Song, 0, len(result.Songs))
	for _, song := range result.Songs {
		if song.ArtistID == artist.ID || strings.EqualFold(song.Artist, artist.Name) {
			songs = append(songs, song)
		}
	}
	if len(songs) == 0 {
		songs = result.Songs
	}
	return songs, nil
}

func (a *App) PlayArtistShuffled(artist subsonic.Artist) {
	a.mu.Lock()
	if a.client != nil && strings.TrimSpace(artist.Name) != "" {
		a.clearQueueLocked()
	}
	a.mu.Unlock()
	go func() {
		songs, err := a.loadArtistSongs(artist)
		if err != nil {
			a.SetNote("Playback error: " + err.Error())
			return
		}
		if len(songs) == 0 {
			a.SetNote("No songs found.")
			return
		}
		a.PlayList(songs, 0, true)
	}()
}

func (a *App) QueueArtistSongs(artist subsonic.Artist, next bool) {
	go func() {
		songs, err := a.loadArtistSongs(artist)
		if err != nil {
			a.SetNote("Could not add artist to queue: " + err.Error())
			return
		}
		if len(songs) == 0 {
			a.SetNote("No songs found.")
			return
		}
		a.queueSongs(songs, next)
	}()
}

func (a *App) StartArtistInstantMix(artist subsonic.Artist) {
	go func() {
		topSongs, err := a.loadArtistSongs(artist)
		if err != nil {
			a.SetNote("Could not start mix: " + err.Error())
			return
		}
		if len(topSongs) == 0 {
			a.SetNote("No songs found.")
			return
		}
		seed := topSongs[rand.IntN(len(topSongs))]
		pool := []subsonic.Song{seed}
		seen := map[string]bool{}
		if seed.ID != "" {
			seen[seed.ID] = true
		}
		order := rand.Perm(len(topSongs))
		for _, idx := range order {
			s := topSongs[idx]
			if s.ID != "" && seen[s.ID] {
				continue
			}
			if s.ID != "" {
				seen[s.ID] = true
			}
			pool = append(pool, s)
		}
		a.mu.Lock()
		client := a.client
		a.mu.Unlock()
		if client != nil && seed.ID != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			similar, similarErr := client.GetSimilarSongs2(ctx, seed.ID, 30)
			cancel()
			if similarErr == nil {
				for _, s := range similar {
					if s.ID != "" && seen[s.ID] {
						continue
					}
					if s.ID != "" {
						seen[s.ID] = true
					}
					pool = append(pool, s)
				}
			}
		}
		if len(pool) > 60 {
			pool = pool[:60]
		}
		a.mu.Lock()
		a.playListLocked(pool, 0, false)
		a.mu.Unlock()
	}()
}

// --- Album and artist favourites ---

func (a *App) albumStarredLocked(album subsonic.Album) bool {
	if a.albumFavOverrides != nil {
		if v, ok := a.albumFavOverrides[album.ID]; ok {
			return v
		}
	}
	return album.Starred != ""
}

func (a *App) artistStarredLocked(artist subsonic.Artist) bool {
	if a.artistFavOverrides != nil {
		if v, ok := a.artistFavOverrides[artist.ID]; ok {
			return v
		}
	}
	return artist.Starred != ""
}

func (a *App) setAlbumStarredLocked(album subsonic.Album, starred bool) {
	if album.ID == "" {
		return
	}
	if a.albumFavOverrides == nil {
		a.albumFavOverrides = map[string]bool{}
	}
	a.albumFavOverrides[album.ID] = starred
	mark := ""
	if starred {
		mark = "1"
	}
	for i := range a.libraryAlbums {
		if a.libraryAlbums[i].ID == album.ID {
			a.libraryAlbums[i].Starred = mark
		}
	}
	if a.detail.Album != nil && a.detail.Album.ID == album.ID {
		copied := *a.detail.Album
		copied.Starred = mark
		a.detail.Album = &copied
	}
	old := a.libraryStarred.Albums
	next := make([]subsonic.Album, 0, len(old)+1)
	found := false
	for _, item := range old {
		if item.ID == album.ID {
			if starred {
				copied := album
				copied.Starred = mark
				next = append(next, copied)
				found = true
			}
			continue
		}
		next = append(next, item)
	}
	if starred && !found {
		copied := album
		copied.Starred = mark
		next = append(next, copied)
	}
	starredCopy := a.libraryStarred
	starredCopy.Albums = next
	a.libraryStarred = starredCopy
}

func (a *App) setArtistStarredLocked(artist subsonic.Artist, starred bool) {
	if artist.ID == "" {
		return
	}
	if a.artistFavOverrides == nil {
		a.artistFavOverrides = map[string]bool{}
	}
	a.artistFavOverrides[artist.ID] = starred
	mark := ""
	if starred {
		mark = "1"
	}
	for i := range a.libraryArtists {
		if a.libraryArtists[i].ID == artist.ID {
			a.libraryArtists[i].Starred = mark
		}
	}
	if a.detail.Artist != nil && a.detail.Artist.ID == artist.ID {
		copied := *a.detail.Artist
		copied.Starred = mark
		a.detail.Artist = &copied
	}
	old := a.libraryStarred.Artists
	next := make([]subsonic.Artist, 0, len(old)+1)
	found := false
	for _, item := range old {
		if item.ID == artist.ID {
			if starred {
				copied := artist
				copied.Starred = mark
				next = append(next, copied)
				found = true
			}
			continue
		}
		next = append(next, item)
	}
	if starred && !found {
		copied := artist
		copied.Starred = mark
		next = append(next, copied)
	}
	starredCopy := a.libraryStarred
	starredCopy.Artists = next
	a.libraryStarred = starredCopy
}

func (a *App) ToggleFavoriteAlbum(album subsonic.Album) {
	a.mu.Lock()
	if a.client == nil || album.ID == "" {
		a.mu.Unlock()
		return
	}
	target := !a.albumStarredLocked(album)
	client := a.client
	id := album.ID
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if target {
			err = client.Star(ctx, id, "album")
		} else {
			err = client.Unstar(ctx, id, "album")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			a.setNoteLocked("Could not update favorite: " + err.Error())
			return
		}
		a.setAlbumStarredLocked(album, target)
	}()
}

func (a *App) ToggleFavoriteArtist(artist subsonic.Artist) {
	a.mu.Lock()
	if a.client == nil || artist.ID == "" {
		a.mu.Unlock()
		return
	}
	target := !a.artistStarredLocked(artist)
	client := a.client
	id := artist.ID
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if target {
			err = client.Star(ctx, id, "artist")
		} else {
			err = client.Unstar(ctx, id, "artist")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			a.setNoteLocked("Could not update favorite: " + err.Error())
			return
		}
		a.setArtistStarredLocked(artist, target)
	}()
}

// RemoveAlbumDownloads deletes every completed download belonging to the
// album, whether it was queued by the album or one song at a time.
func (a *App) RemoveAlbumDownloads(album subsonic.Album) {
	a.mu.Lock()
	if a.downloads == nil || album.ID == "" {
		a.mu.Unlock()
		return
	}
	albumSongs := map[string]bool{}
	for _, song := range a.librarySongs {
		if song.AlbumID == album.ID && song.ID != "" {
			albumSongs[song.ID] = true
		}
	}
	if a.detail.Album != nil && a.detail.Album.ID == album.ID {
		for _, song := range a.detail.Album.Songs {
			if song.ID != "" {
				albumSongs[song.ID] = true
			}
		}
	}
	var jobIDs []string
	seenJobs := map[string]bool{}
	for _, job := range a.downloads.Jobs() {
		if job.Status != downloads.StatusCompleted {
			continue
		}
		if job.Group == "album:"+album.ID || (job.SongID != "" && albumSongs[job.SongID]) {
			if !seenJobs[job.ID] {
				seenJobs[job.ID] = true
				jobIDs = append(jobIDs, job.ID)
			}
		}
	}
	a.mu.Unlock()
	for _, id := range jobIDs {
		a.DownloadRemove(id, true)
	}
}
