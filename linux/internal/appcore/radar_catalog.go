package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// radarAlbum is one release in Deezer's artist discography.
type radarAlbum struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	ReleaseDate string `json:"release_date"`
	RecordType  string `json:"record_type"`
	CoverMedium string `json:"cover_medium"`
	Link        string `json:"link"`
}

type radarArtistHit struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	NBFan int    `json:"nb_fan"`
}

type radarArtistSearchResponse struct {
	Data *[]radarArtistHit `json:"data"`
}

type radarAlbumsResponse struct {
	Data *[]radarAlbum `json:"data"`
}

type radarTracksResponse struct {
	Data *[]RadarTrack `json:"data"`
}

// radarCatalogClient talks to Deezer's keyless public catalogue. It paces calls
// under Deezer's quota and caches artist-id lookups for the session.
type radarCatalogClient struct {
	baseURL string
	http    *http.Client
	spacing time.Duration

	paceMu sync.Mutex
	next   time.Time

	artistMu  sync.Mutex
	artistIDs map[string]string // folded name -> id, "" means not found
}

func newRadarCatalogClient() *radarCatalogClient {
	return &radarCatalogClient{
		baseURL:   "https://api.deezer.com",
		http:      &http.Client{Timeout: 15 * time.Second},
		spacing:   120 * time.Millisecond,
		artistIDs: map[string]string{},
	}
}

func (c *radarCatalogClient) wait(ctx context.Context) error {
	if c == nil || c.spacing <= 0 {
		return nil
	}
	c.paceMu.Lock()
	now := time.Now()
	slot := now
	if c.next.After(slot) {
		slot = c.next
	}
	c.next = slot.Add(c.spacing)
	c.paceMu.Unlock()
	delay := slot.Sub(now)
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *radarCatalogClient) getJSON(ctx context.Context, endpoint string, query url.Values, out any) error {
	if c == nil {
		return errors.New("deezer: catalogue unavailable")
	}
	if err := c.wait(ctx); err != nil {
		return err
	}
	base := strings.TrimRight(strings.TrimSpace(c.baseURL), "/")
	if base == "" {
		base = "https://api.deezer.com"
	}
	u, err := url.Parse(base + endpoint)
	if err != nil {
		return fmt.Errorf("deezer: invalid URL: %w", err)
	}
	if len(query) > 0 {
		q := u.Query()
		for k, values := range query {
			for _, v := range values {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	client := c.http
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("deezer: HTTP %d", resp.StatusCode)
	}
	var failure struct {
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &failure) == nil && failure.Error != nil {
		message := strings.TrimSpace(failure.Error.Message)
		if message == "" {
			message = "error " + strconv.Itoa(failure.Error.Code)
		}
		return fmt.Errorf("deezer: %s", message)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("deezer: decode: %w", err)
	}
	return nil
}

// artistID resolves an artist name to Deezer's id. The second result is false
// when Deezer knows no artist of that exact name; err is set when the lookup
// failed and should not be cached as "no such artist".
func (c *radarCatalogClient) artistID(ctx context.Context, name string) (string, bool, error) {
	key := radarNameKey(name)
	if key == "" {
		return "", false, nil
	}
	c.artistMu.Lock()
	if id, ok := c.artistIDs[key]; ok {
		c.artistMu.Unlock()
		return id, id != "", nil
	}
	c.artistMu.Unlock()

	query := url.Values{}
	query.Set("q", name)
	query.Set("limit", "10")
	var response radarArtistSearchResponse
	if err := c.getJSON(ctx, "/search/artist", query, &response); err != nil {
		return "", false, err
	}
	if response.Data == nil {
		return "", false, errors.New("deezer: empty artist search")
	}
	bestID := 0
	bestFans := -1
	for _, hit := range *response.Data {
		if radarNameKey(hit.Name) != key {
			continue
		}
		if hit.NBFan > bestFans || (hit.NBFan == bestFans && (bestID == 0 || hit.ID < bestID)) {
			bestID = hit.ID
			bestFans = hit.NBFan
		}
	}
	id := ""
	if bestID != 0 {
		id = strconv.Itoa(bestID)
	}
	c.artistMu.Lock()
	if c.artistIDs == nil {
		c.artistIDs = map[string]string{}
	}
	c.artistIDs[key] = id
	c.artistMu.Unlock()
	return id, id != "", nil
}

func (c *radarCatalogClient) albums(ctx context.Context, artistID string) ([]radarAlbum, error) {
	artistID = strings.TrimSpace(artistID)
	if _, err := strconv.Atoi(artistID); err != nil {
		return nil, errors.New("deezer: invalid artist id")
	}
	query := url.Values{}
	query.Set("limit", "300")
	var response radarAlbumsResponse
	if err := c.getJSON(ctx, "/artist/"+artistID+"/albums", query, &response); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return nil, errors.New("deezer: empty discography")
	}
	return *response.Data, nil
}

func (c *radarCatalogClient) tracks(ctx context.Context, albumID string) ([]RadarTrack, error) {
	albumID = strings.TrimSpace(albumID)
	if _, err := strconv.Atoi(albumID); err != nil {
		return nil, errors.New("deezer: invalid album id")
	}
	query := url.Values{}
	query.Set("limit", "200")
	var response radarTracksResponse
	if err := c.getJSON(ctx, "/album/"+albumID+"/tracks", query, &response); err != nil {
		return nil, err
	}
	if response.Data == nil {
		return []RadarTrack{}, nil
	}
	return *response.Data, nil
}
