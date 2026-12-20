package subsonic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (c *Client) Ping(ctx context.Context) (bool, error) {
	_, err := c.do(ctx, "ping", nil, "", nil)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) GetAlbumList2(ctx context.Context, kind string, size, offset int, musicFolderID string) ([]Album, error) {
	params := url.Values{}
	params.Set("type", kind)
	params.Set("size", strconv.Itoa(size))
	params.Set("offset", strconv.Itoa(offset))
	if musicFolderID != "" {
		params.Add("musicFolderId", musicFolderID)
	}
	var wrapper struct {
		Albums []Album `json:"album"`
	}
	if _, err := c.do(ctx, "getAlbumList2", params, "albumList2", &wrapper); err != nil {
		return nil, err
	}
	return wrapper.Albums, nil
}

func (c *Client) GetAlbum(ctx context.Context, id string) (AlbumWithSongs, error) {
	params := url.Values{}
	params.Set("id", id)
	var album AlbumWithSongs
	if _, err := c.do(ctx, "getAlbum", params, "album", &album); err != nil {
		return AlbumWithSongs{}, err
	}
	return album, nil
}

func (c *Client) GetArtists(ctx context.Context, musicFolderID string) ([]Artist, error) {
	params := url.Values{}
	if musicFolderID != "" {
		params.Add("musicFolderId", musicFolderID)
	}
	var wrapper struct {
		Index []struct {
			Artists []Artist `json:"artist"`
		} `json:"index"`
	}
	if _, err := c.do(ctx, "getArtists", params, "artists", &wrapper); err != nil {
		return nil, err
	}
	out := make([]Artist, 0)
	for _, idx := range wrapper.Index {
		out = append(out, idx.Artists...)
	}
	return out, nil
}

func (c *Client) GetArtist(ctx context.Context, id string) (ArtistWithAlbums, error) {
	params := url.Values{}
	params.Set("id", id)
	var artist ArtistWithAlbums
	if _, err := c.do(ctx, "getArtist", params, "artist", &artist); err != nil {
		return ArtistWithAlbums{}, err
	}
	return artist, nil
}

func (c *Client) GetPlaylists(ctx context.Context) ([]Playlist, error) {
	var wrapper struct {
		Playlists []Playlist `json:"playlist"`
	}
	if _, err := c.do(ctx, "getPlaylists", nil, "playlists", &wrapper); err != nil {
		return nil, err
	}
	return wrapper.Playlists, nil
}

// GetSong returns the server's full metadata for one song.
func (c *Client) GetSong(ctx context.Context, id string) (Song, error) {
	params := url.Values{}
	params.Set("id", id)
	var song Song
	if _, err := c.do(ctx, "getSong", params, "song", &song); err != nil {
		return Song{}, err
	}
	return song, nil
}

func (c *Client) GetPlaylist(ctx context.Context, id string) (PlaylistWithSongs, error) {
	params := url.Values{}
	params.Set("id", id)
	var playlist PlaylistWithSongs
	if _, err := c.do(ctx, "getPlaylist", params, "playlist", &playlist); err != nil {
		return PlaylistWithSongs{}, err
	}
	return playlist, nil
}

// doRaw performs a non-cacheable mutation request and returns the raw response
// object, allowing endpoints with alternative response shapes to be decoded.
func (c *Client) doRaw(ctx context.Context, endpoint string, params url.Values) (ResponseInfo, json.RawMessage, error) {
	rawURL, err := c.buildURL(endpoint, params)
	if err != nil {
		return ResponseInfo{}, nil, err
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		status, header, body, err := c.fetch(ctx, rawURL)
		if err != nil {
			return ResponseInfo{}, nil, err
		}
		if status < 200 || status >= 300 {
			apiErr := &apiHTTPError{Code: status, Body: trimBody(body)}
			if status == http.StatusTooManyRequests {
				c.setCooldown(retryDelay(header))
				lastErr = apiErr
				if attempt == 0 {
					continue
				}
			} else if status >= 500 {
				c.setCooldown(400 * time.Millisecond)
			}
			return ResponseInfo{}, nil, apiErr
		}
		info, raw, parseErr := parseEnvelope(body)
		if parseErr != nil {
			return info, raw, parseErr
		}
		return info, raw, nil
	}
	if lastErr != nil {
		return ResponseInfo{}, nil, lastErr
	}
	return ResponseInfo{}, nil, nil
}

func decodePlaylistValue(raw json.RawMessage) (*Playlist, bool, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, false, nil
	}
	switch trimmed[0] {
	case '[':
		var list []Playlist
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, false, err
		}
		if len(list) == 0 {
			return nil, false, nil
		}
		return &list[0], true, nil
	case '{':
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, false, err
		}
		if nested, ok := fields["playlist"]; ok {
			return decodePlaylistValue(nested)
		}
		var playlist Playlist
		if err := json.Unmarshal(raw, &playlist); err != nil {
			return nil, false, err
		}
		return &playlist, true, nil
	default:
		return nil, false, nil
	}
}

func decodeCreatedPlaylist(raw json.RawMessage) (*Playlist, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var top struct {
		Playlist  json.RawMessage `json:"playlist"`
		Playlists json.RawMessage `json:"playlists"`
	}
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, err
	}
	for _, value := range []json.RawMessage{top.Playlist, top.Playlists} {
		if playlist, ok, err := decodePlaylistValue(value); err != nil {
			return nil, err
		} else if ok {
			return playlist, nil
		}
	}
	return nil, nil
}

func (c *Client) CreatePlaylist(ctx context.Context, name string, songIDs []string, playlistID string) (*Playlist, error) {
	params := url.Values{}
	if playlistID != "" {
		params.Set("playlistId", playlistID)
	} else {
		params.Set("name", name)
	}
	for _, id := range songIDs {
		if id == "" {
			continue
		}
		params.Add("songId", id)
	}
	_, raw, err := c.doRaw(ctx, "createPlaylist", params)
	if err != nil {
		return nil, err
	}
	c.invalidateCache()
	playlist, err := decodeCreatedPlaylist(raw)
	if err != nil {
		return nil, err
	}
	return playlist, nil
}

func (c *Client) UpdatePlaylist(ctx context.Context, id string, name, comment *string, public *bool, addSongIDs []string, removeIndexes []int) error {
	params := url.Values{}
	params.Set("playlistId", id)
	if name != nil {
		params.Set("name", *name)
	}
	if comment != nil {
		params.Set("comment", *comment)
	}
	if public != nil {
		params.Set("public", strconv.FormatBool(*public))
	}
	for _, songID := range addSongIDs {
		if songID == "" {
			continue
		}
		params.Add("songIdToAdd", songID)
	}
	for _, index := range removeIndexes {
		if index < 0 {
			continue
		}
		params.Add("songIndexToRemove", strconv.Itoa(index))
	}
	_, err := c.do(ctx, "updatePlaylist", params, "", nil)
	if err == nil {
		c.invalidateCache()
	}
	return err
}

func (c *Client) DeletePlaylist(ctx context.Context, id string) error {
	params := url.Values{}
	params.Set("id", id)
	_, err := c.do(ctx, "deletePlaylist", params, "", nil)
	if err == nil {
		c.invalidateCache()
	}
	return err
}

func (c *Client) Search3(ctx context.Context, query string, artistCount, albumCount, songCount int) (SearchResult3, error) {
	return c.Search3Offset(ctx, query, artistCount, albumCount, songCount, 0, 0, 0)
}

func (c *Client) Search3Offset(ctx context.Context, query string, artistCount, albumCount, songCount, artistOffset, albumOffset, songOffset int) (SearchResult3, error) {
	params := url.Values{}
	params.Set("query", query)
	params.Set("artistCount", strconv.Itoa(artistCount))
	params.Set("albumCount", strconv.Itoa(albumCount))
	params.Set("songCount", strconv.Itoa(songCount))
	if artistOffset > 0 {
		params.Set("artistOffset", strconv.Itoa(artistOffset))
	}
	if albumOffset > 0 {
		params.Set("albumOffset", strconv.Itoa(albumOffset))
	}
	if songOffset > 0 {
		params.Set("songOffset", strconv.Itoa(songOffset))
	}
	var result SearchResult3
	if _, err := c.do(ctx, "search3", params, "searchResult3", &result); err != nil {
		return SearchResult3{}, err
	}
	return result, nil
}

func (c *Client) GetStarred2(ctx context.Context) (Starred2, error) {
	var result Starred2
	if _, err := c.do(ctx, "getStarred2", nil, "starred2", &result); err != nil {
		return Starred2{}, err
	}
	return result, nil
}

func (c *Client) GetRandomSongs(ctx context.Context, size int) ([]Song, error) {
	params := url.Values{}
	params.Set("size", strconv.Itoa(size))
	var wrapper struct {
		Songs []Song `json:"song"`
	}
	if _, err := c.do(ctx, "getRandomSongs", params, "randomSongs", &wrapper); err != nil {
		return nil, err
	}
	return wrapper.Songs, nil
}

func (c *Client) GetSimilarSongs2(ctx context.Context, id string, count int) ([]Song, error) {
	params := url.Values{}
	params.Set("id", id)
	params.Set("count", strconv.Itoa(count))
	var wrapper struct {
		Songs []Song `json:"song"`
	}
	if _, err := c.do(ctx, "getSimilarSongs2", params, "similarSongs2", &wrapper); err != nil {
		return nil, err
	}
	return wrapper.Songs, nil
}

func (c *Client) Star(ctx context.Context, id, kind string) error {
	params := url.Values{}
	switch kind {
	case "album":
		params.Set("albumId", id)
	case "artist":
		params.Set("artistId", id)
	default:
		params.Set("id", id)
	}
	_, err := c.do(ctx, "star", params, "", nil)
	if err == nil {
		c.invalidateCache()
	}
	return err
}

func (c *Client) Unstar(ctx context.Context, id, kind string) error {
	params := url.Values{}
	switch kind {
	case "album":
		params.Set("albumId", id)
	case "artist":
		params.Set("artistId", id)
	default:
		params.Set("id", id)
	}
	_, err := c.do(ctx, "unstar", params, "", nil)
	if err == nil {
		c.invalidateCache()
	}
	return err
}

func (c *Client) SetRating(ctx context.Context, id string, rating int) error {
	params := url.Values{}
	params.Set("id", id)
	params.Set("rating", strconv.Itoa(rating))
	_, err := c.do(ctx, "setRating", params, "", nil)
	if err == nil {
		c.invalidateCache()
	}
	return err
}

func (c *Client) Scrobble(ctx context.Context, id string, submission bool) error {
	params := url.Values{}
	params.Set("id", id)
	params.Set("submission", strconv.FormatBool(submission))
	_, err := c.do(ctx, "scrobble", params, "", nil)
	return err
}

func (c *Client) SavePlayQueue(ctx context.Context, ids []string, current string, positionMS int64) error {
	params := url.Values{}
	for _, id := range ids {
		params.Add("id", id)
	}
	params.Set("current", current)
	params.Set("position", strconv.FormatInt(positionMS, 10))
	_, err := c.do(ctx, "savePlayQueue", params, "", nil)
	return err
}

func (c *Client) GetPlayQueue(ctx context.Context) (PlayQueue, error) {
	var queue PlayQueue
	if _, err := c.do(ctx, "getPlayQueue", nil, "playQueue", &queue); err != nil {
		return PlayQueue{}, err
	}
	return queue, nil
}

func (c *Client) GetGenres(ctx context.Context) ([]GenreEntry, error) {
	var wrapper struct {
		Genre []GenreEntry `json:"genre"`
	}
	if _, err := c.do(ctx, "getGenres", nil, "genres", &wrapper); err != nil {
		return nil, err
	}
	return wrapper.Genre, nil
}

func (c *Client) GetMusicFolders(ctx context.Context) ([]MusicFolder, error) {
	var wrapper struct {
		MusicFolder []MusicFolder `json:"musicFolder"`
	}
	if _, err := c.do(ctx, "getMusicFolders", nil, "musicFolders", &wrapper); err != nil {
		return nil, err
	}
	return wrapper.MusicFolder, nil
}

func (c *Client) GetScanStatus(ctx context.Context) (ScanStatus, error) {
	var status ScanStatus
	if _, err := c.do(ctx, "getScanStatus", nil, "scanStatus", &status); err != nil {
		return ScanStatus{}, err
	}
	return status, nil
}

func (c *Client) StartScan(ctx context.Context, full bool) (ScanStatus, error) {
	_ = full
	var status ScanStatus
	if _, err := c.do(ctx, "startScan", nil, "scanStatus", &status); err != nil {
		return ScanStatus{}, err
	}
	return status, nil
}
