// Package songlink resolves streaming-platform links for a song.
//
// The old odesli.co (song.link) API rejects unauthenticated callers, so links
// are resolved from free, key-less search APIs:
//   - iTunes Search -> a real Apple Music link plus the track id used to build
//     a song.link universal link.
//   - Deezer Search -> a real Deezer link plus the track id used as a fallback
//     for the universal link.
//   - Spotify, YouTube Music and Yandex Music have no key-less lookup, so they
//     use search URLs and are marked IsSearch so the UI can say so honestly.
package songlink

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// PlatformLink is one resolved destination. IsSearch marks key-less fallbacks
// where the URL opens a search page rather than the song itself.
type PlatformLink struct {
	URL      string
	IsSearch bool
}

// SongLinks holds the destinations shown by the share sheet. A nil platform
// link means no catalogue match was found for it.
type SongLinks struct {
	PageURL      string
	Spotify      *PlatformLink
	AppleMusic   *PlatformLink
	YouTubeMusic *PlatformLink
	Deezer       *PlatformLink
	Yandex       *PlatformLink
}

type catalogueMatch struct {
	url     string
	trackID int64
}

// Service caches links by lowercased title and artist.
type Service struct {
	client     *http.Client
	itunesBase string
	deezerBase string

	mu    sync.Mutex
	cache map[string]SongLinks
}

// NewService returns a resolver using a ten-second HTTP timeout.
func NewService() *Service {
	return &Service{
		client:     &http.Client{Timeout: 10 * time.Second},
		itunesBase: "https://itunes.apple.com",
		deezerBase: "https://api.deezer.com",
		cache:      map[string]SongLinks{},
	}
}

// NewServiceWithHTTPClient returns a resolver with the default catalogue
// endpoints and a caller-supplied HTTP client (used by tests and custom hosts).
func NewServiceWithHTTPClient(client *http.Client) *Service {
	svc := NewService()
	if client != nil {
		svc.client = client
	}
	return svc
}

func newServiceWithBases(client *http.Client, itunesBase, deezerBase string) *Service {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Service{
		client:     client,
		itunesBase: strings.TrimRight(itunesBase, "/"),
		deezerBase: strings.TrimRight(deezerBase, "/"),
		cache:      map[string]SongLinks{},
	}
}

func cacheKey(title, artist string) string {
	return strings.ToLower(strings.TrimSpace(title)) + "|" + strings.ToLower(strings.TrimSpace(artist))
}

// FetchLinks resolves and caches links for a song. It always returns a
// non-nil result: even when both catalogue lookups fail, the search URLs and
// their IsSearch markers are still useful.
func (s *Service) FetchLinks(ctx context.Context, title, artist string) SongLinks {
	if s == nil {
		return SongLinks{}
	}
	key := cacheKey(title, artist)
	s.mu.Lock()
	if cached, ok := s.cache[key]; ok {
		links := cloneLinks(cached)
		s.mu.Unlock()
		return links
	}
	s.mu.Unlock()

	links := s.fetchLinks(ctx, strings.TrimSpace(title), strings.TrimSpace(artist))
	s.putCache(key, links)
	return links
}

// FetchAlbumLinks resolves and caches streaming-platform links for an album.
// It uses album.link universal URLs (iTunes collection ID or Deezer album ID)
// and marks Spotify, YouTube Music, and Yandex Music fallbacks as IsSearch.
func (s *Service) FetchAlbumLinks(ctx context.Context, album, artist string) SongLinks {
	if s == nil {
		return SongLinks{}
	}
	key := "album|" + cacheKey(album, artist)
	s.mu.Lock()
	if cached, ok := s.cache[key]; ok {
		links := cloneLinks(cached)
		s.mu.Unlock()
		return links
	}
	s.mu.Unlock()

	links := s.fetchAlbumLinks(ctx, strings.TrimSpace(album), strings.TrimSpace(artist))
	s.putCache(key, links)
	return links
}

func (s *Service) putCache(key string, links SongLinks) {
	s.mu.Lock()
	if len(s.cache) >= 64 {
		// Keep memory bounded without adding an LRU dependency.
		for k := range s.cache {
			delete(s.cache, k)
			if len(s.cache) < 48 {
				break
			}
		}
	}
	s.cache[key] = cloneLinks(links)
	s.mu.Unlock()
}

func cloneLink(p *PlatformLink) *PlatformLink {
	if p == nil {
		return nil
	}
	copied := *p
	return &copied
}

func cloneLinks(in SongLinks) SongLinks {
	return SongLinks{
		PageURL:      in.PageURL,
		Spotify:      cloneLink(in.Spotify),
		AppleMusic:   cloneLink(in.AppleMusic),
		YouTubeMusic: cloneLink(in.YouTubeMusic),
		Deezer:       cloneLink(in.Deezer),
		Yandex:       cloneLink(in.Yandex),
	}
}

func (s *Service) fetchLinks(ctx context.Context, title, artist string) SongLinks {
	country := localeCountry()
	itunesCh := make(chan *catalogueMatch, 1)
	deezerCh := make(chan *catalogueMatch, 1)
	go func() { itunesCh <- s.searchITunes(ctx, title, artist, country) }()
	go func() { deezerCh <- s.searchDeezer(ctx, title, artist) }()
	itunes := <-itunesCh
	deezer := <-deezerCh

	pageURL := ""
	if itunes != nil {
		pageURL = fmt.Sprintf("https://song.link/i/%d", itunes.trackID)
	} else if deezer != nil {
		pageURL = fmt.Sprintf("https://song.link/d/%d", deezer.trackID)
	}

	links := SongLinks{
		PageURL: pageURL,
		Spotify: &PlatformLink{
			URL:      spotifySearchURL(title, artist),
			IsSearch: true,
		},
		YouTubeMusic: &PlatformLink{
			URL:      youtubeMusicSearchURL(title, artist),
			IsSearch: true,
		},
		Yandex: &PlatformLink{
			URL:      yandexSearchURL(title, artist),
			IsSearch: true,
		},
	}
	if itunes != nil {
		links.AppleMusic = &PlatformLink{URL: itunes.url}
	}
	if deezer != nil {
		links.Deezer = &PlatformLink{URL: deezer.url}
	}
	return links
}

func (s *Service) fetchAlbumLinks(ctx context.Context, album, artist string) SongLinks {
	country := localeCountry()
	itunesCh := make(chan *catalogueMatch, 1)
	deezerCh := make(chan *catalogueMatch, 1)
	go func() { itunesCh <- s.searchITunesAlbum(ctx, album, artist, country) }()
	go func() { deezerCh <- s.searchDeezerAlbum(ctx, album, artist) }()
	itunes := <-itunesCh
	deezer := <-deezerCh

	pageURL := ""
	if itunes != nil {
		pageURL = fmt.Sprintf("https://album.link/i/%d", itunes.trackID)
	} else if deezer != nil {
		pageURL = fmt.Sprintf("https://album.link/d/%d", deezer.trackID)
	}

	links := SongLinks{
		PageURL: pageURL,
		Spotify: &PlatformLink{
			URL:      spotifySearchURL(album, artist),
			IsSearch: true,
		},
		YouTubeMusic: &PlatformLink{
			URL:      youtubeMusicSearchURL(album, artist),
			IsSearch: true,
		},
		Yandex: &PlatformLink{
			URL:      yandexSearchURL(album, artist),
			IsSearch: true,
		},
	}
	if itunes != nil {
		links.AppleMusic = &PlatformLink{URL: itunes.url}
	}
	if deezer != nil {
		links.Deezer = &PlatformLink{URL: deezer.url}
	}
	return links
}

func localeCountry() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" || value == "C" || value == "POSIX" {
			continue
		}
		if dot := strings.IndexAny(value, ".@"); dot >= 0 {
			value = value[:dot]
		}
		if under := strings.LastIndex(value, "_"); under >= 0 && under+1 < len(value) {
			region := strings.ToUpper(value[under+1:])
			if len(region) == 2 {
				return region
			}
		}
	}
	return "US"
}

func (s *Service) getJSON(ctx context.Context, rawURL string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}

type itunesSearchResponse struct {
	ResultCount int           `json:"resultCount"`
	Results     []itunesTrack `json:"results"`
}

type itunesTrack struct {
	TrackID      int64  `json:"trackId"`
	TrackViewURL string `json:"trackViewUrl"`
	TrackName    string `json:"trackName"`
	ArtistName   string `json:"artistName"`
}

func (s *Service) searchITunes(ctx context.Context, title, artist, country string) *catalogueMatch {
	searchQuery := strings.TrimSpace(PrimaryArtist(artist) + " " + CleanTitle(title))
	u, err := url.Parse(s.itunesBase + "/search")
	if err != nil {
		return nil
	}
	q := u.Query()
	q.Set("term", searchQuery)
	q.Set("media", "music")
	q.Set("entity", "song")
	q.Set("country", country)
	q.Set("limit", "10")
	u.RawQuery = q.Encode()

	var decoded itunesSearchResponse
	if _, err := s.getJSON(ctx, u.String(), &decoded); err != nil {
		return nil
	}
	target := CleanTitle(title)
	var best *itunesTrack
	bestScore := 0
	for i := range decoded.Results {
		track := &decoded.Results[i]
		if !ArtistMatches(track.ArtistName, artist) {
			continue
		}
		score := TitleScore(track.TrackName, target)
		if score <= 0 {
			continue
		}
		if best == nil || score > bestScore ||
			(score == bestScore && !IsExactArtist(best.ArtistName, artist) && IsExactArtist(track.ArtistName, artist)) {
			best = track
			bestScore = score
		}
	}
	if best == nil || best.TrackID == 0 || best.TrackViewURL == "" {
		return nil
	}
	return &catalogueMatch{url: CleanStoreURL(best.TrackViewURL), trackID: best.TrackID}
}

type deezerSearchResponse struct {
	Data []deezerTrack `json:"data"`
}

type deezerTrack struct {
	ID     int64         `json:"id"`
	Title  string        `json:"title"`
	Link   string        `json:"link"`
	Artist *deezerArtist `json:"artist"`
}

type deezerArtist struct {
	Name string `json:"name"`
}

func (s *Service) searchDeezer(ctx context.Context, title, artist string) *catalogueMatch {
	safeArtist := strings.ReplaceAll(PrimaryArtist(artist), `"`, `\"`)
	safeTitle := strings.ReplaceAll(CleanTitle(title), `"`, `\"`)
	u, err := url.Parse(s.deezerBase + "/search")
	if err != nil {
		return nil
	}
	q := u.Query()
	q.Set("q", fmt.Sprintf(`artist:"%s" track:"%s"`, safeArtist, safeTitle))
	q.Set("limit", "5")
	u.RawQuery = q.Encode()

	var decoded deezerSearchResponse
	if _, err := s.getJSON(ctx, u.String(), &decoded); err != nil {
		return nil
	}
	target := CleanTitle(title)
	var best *deezerTrack
	bestScore := 0
	for i := range decoded.Data {
		track := &decoded.Data[i]
		artistName := ""
		if track.Artist != nil {
			artistName = track.Artist.Name
		}
		if !ArtistMatches(artistName, artist) {
			continue
		}
		score := TitleScore(track.Title, target)
		if score <= 0 {
			continue
		}
		if best == nil || score > bestScore ||
			(score == bestScore && !IsExactArtist(bestArtistName(best), artist) && IsExactArtist(artistName, artist)) {
			best = track
			bestScore = score
		}
	}
	if best == nil || best.ID == 0 || best.Link == "" {
		return nil
	}
	return &catalogueMatch{url: best.Link, trackID: best.ID}
}

func bestArtistName(track *deezerTrack) string {
	if track == nil || track.Artist == nil {
		return ""
	}
	return track.Artist.Name
}

type itunesAlbumSearchResponse struct {
	ResultCount int           `json:"resultCount"`
	Results     []itunesAlbum `json:"results"`
}

type itunesAlbum struct {
	CollectionID      int64  `json:"collectionId"`
	CollectionViewURL string `json:"collectionViewUrl"`
	CollectionName    string `json:"collectionName"`
	ArtistName        string `json:"artistName"`
}

func (s *Service) searchITunesAlbum(ctx context.Context, album, artist, country string) *catalogueMatch {
	searchQuery := strings.TrimSpace(PrimaryArtist(artist) + " " + CleanTitle(album))
	u, err := url.Parse(s.itunesBase + "/search")
	if err != nil {
		return nil
	}
	q := u.Query()
	q.Set("term", searchQuery)
	q.Set("media", "music")
	q.Set("entity", "album")
	q.Set("country", country)
	q.Set("limit", "10")
	u.RawQuery = q.Encode()

	var decoded itunesAlbumSearchResponse
	if _, err := s.getJSON(ctx, u.String(), &decoded); err != nil {
		return nil
	}
	target := CleanTitle(album)
	var best *itunesAlbum
	bestScore := 0
	for i := range decoded.Results {
		item := &decoded.Results[i]
		if !ArtistMatches(item.ArtistName, artist) {
			continue
		}
		score := TitleScore(item.CollectionName, target)
		if score <= 0 {
			continue
		}
		if best == nil || score > bestScore ||
			(score == bestScore && !IsExactArtist(best.ArtistName, artist) && IsExactArtist(item.ArtistName, artist)) {
			best = item
			bestScore = score
		}
	}
	if best == nil || best.CollectionID == 0 || best.CollectionViewURL == "" {
		return nil
	}
	return &catalogueMatch{url: CleanStoreURL(best.CollectionViewURL), trackID: best.CollectionID}
}

type deezerAlbumSearchResponse struct {
	Data []deezerAlbum `json:"data"`
}

type deezerAlbum struct {
	ID     int64         `json:"id"`
	Title  string        `json:"title"`
	Link   string        `json:"link"`
	Artist *deezerArtist `json:"artist"`
}

func (s *Service) searchDeezerAlbum(ctx context.Context, album, artist string) *catalogueMatch {
	safeArtist := strings.ReplaceAll(PrimaryArtist(artist), `"`, `\"`)
	safeAlbum := strings.ReplaceAll(CleanTitle(album), `"`, `\"`)
	u, err := url.Parse(s.deezerBase + "/search/album")
	if err != nil {
		return nil
	}
	q := u.Query()
	q.Set("q", fmt.Sprintf(`artist:"%s" album:"%s"`, safeArtist, safeAlbum))
	q.Set("limit", "5")
	u.RawQuery = q.Encode()

	var decoded deezerAlbumSearchResponse
	if _, err := s.getJSON(ctx, u.String(), &decoded); err != nil {
		return nil
	}
	target := CleanTitle(album)
	var best *deezerAlbum
	bestScore := 0
	for i := range decoded.Data {
		item := &decoded.Data[i]
		artistName := ""
		if item.Artist != nil {
			artistName = item.Artist.Name
		}
		if !ArtistMatches(artistName, artist) {
			continue
		}
		score := TitleScore(item.Title, target)
		if score <= 0 {
			continue
		}
		if best == nil || score > bestScore ||
			(score == bestScore && !IsExactArtist(bestAlbumArtistName(best), artist) && IsExactArtist(artistName, artist)) {
			best = item
			bestScore = score
		}
	}
	if best == nil || best.ID == 0 || best.Link == "" {
		return nil
	}
	return &catalogueMatch{url: best.Link, trackID: best.ID}
}

func bestAlbumArtistName(album *deezerAlbum) string {
	if album == nil || album.Artist == nil {
		return ""
	}
	return album.Artist.Name
}

// --- Song query helpers ---

var featBracketPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\s*[\(\[](?:feat|ft)\.?\s[^\)\]]*[\)\]]`),
	regexp.MustCompile(`(?i)\s*[\(\[]featuring\s[^\)\]]*[\)\]]`),
	regexp.MustCompile(`(?i)\s*[\(\[]with\s[^\)\]]*[\)\]]`),
	regexp.MustCompile(`(?i)\s+(?:feat|ft)\.?\s.*$`),
	regexp.MustCompile(`(?i)\s+featuring\s.*$`),
}

var bracketQualifierPattern = regexp.MustCompile(`(?i)\s*[\[\(].*?[\]\)]`)

var foldReplacer = strings.NewReplacer(
	"\u2019", "'",
	"\u2018", "'",
	"\u02bc", "'",
)

// Fold lowercases text and removes diacritics and typographic apostrophes.
func Fold(s string) string {
	s = foldReplacer.Replace(s)
	s = norm.NFD.String(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func hasWordPrefix(s, prefix string) bool {
	if !strings.HasPrefix(s, prefix) {
		return false
	}
	rest := s[len(prefix):]
	if rest == "" {
		return true
	}
	for _, r := range rest {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}
	return true
}

// PrimaryArtist returns the lead artist from a multi-artist credit string.
func PrimaryArtist(artist string) string {
	separators := []string{" • ", " •", "• ", "•", " feat.", " feat ", " featuring",
		" ft.", " ft ", " & ", ", ", " x ", " vs. ", " vs ", " with ", " / ", ";"}
	result := artist
	for _, sep := range separators {
		idx := strings.Index(strings.ToLower(result), strings.ToLower(sep))
		if idx < 0 {
			continue
		}
		head := strings.TrimSpace(result[:idx])
		if head == "" {
			result = result[idx+len(sep):]
		} else {
			result = head
		}
	}
	return strings.TrimSpace(result)
}

// CleanTitle strips featured-artist clutter while keeping meaningful
// parentheticals such as remix names.
func CleanTitle(title string) string {
	t := title
	for _, p := range featBracketPatterns {
		t = p.ReplaceAllString(t, "")
	}
	for len(t) > 0 {
		last := t[len(t)-1]
		if last != ')' && last != ']' {
			break
		}
		open := byte('(')
		if last == ']' {
			open = '['
		}
		if strings.Count(t, string(last)) <= strings.Count(t, string(open)) {
			break
		}
		t = t[:len(t)-1]
	}
	t = strings.TrimSpace(t)
	if t == "" {
		return strings.TrimSpace(title)
	}
	return t
}

// ArtistMatches reports whether a catalogue artist corresponds to the query.
func ArtistMatches(candidate, query string) bool {
	c := Fold(candidate)
	q := Fold(PrimaryArtist(query))
	if len([]rune(c)) < 2 || len([]rune(q)) < 2 {
		return false
	}
	if c == q {
		return true
	}
	return hasWordPrefix(c, q) || hasWordPrefix(q, c)
}

// IsExactArtist reports whether the candidate names exactly the queried artist.
func IsExactArtist(candidate, query string) bool {
	c := Fold(candidate)
	return c == Fold(query) || c == Fold(PrimaryArtist(query))
}

// TitleScore ranks a candidate title against the target. Zero rejects it.
func TitleScore(trackName, target string) int {
	n := Fold(trackName)
	t := Fold(target)
	if n == "" || t == "" {
		return 0
	}
	if n == t {
		return 1000
	}
	stripped := strings.TrimSpace(bracketQualifierPattern.ReplaceAllString(n, ""))
	if stripped == t {
		return 700 - min(len(n), 99)
	}
	if strings.Contains(n, t) || strings.Contains(t, n) {
		cn, ct := len([]rune(n)), len([]rune(t))
		overlap := (100 * min(cn, ct)) / max(cn, ct)
		return 200 + overlap
	}
	return 0
}

// FallbackQuery builds a de-bulleted free-text search query.
func FallbackQuery(title, artist string) string {
	cleanedArtist := strings.ReplaceAll(artist, "•", " ")
	fields := strings.Fields(cleanedArtist + " " + title)
	return strings.Join(fields, " ")
}

// EncodeQuery percent-encodes free text for paths and query values.
func EncodeQuery(s string) string {
	const upperhex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperhex[c>>4])
		b.WriteByte(upperhex[c&0x0f])
	}
	return b.String()
}

func spotifySearchURL(title, artist string) string {
	return "https://open.spotify.com/search/" + EncodeQuery(FallbackQuery(title, artist))
}

func youtubeMusicSearchURL(title, artist string) string {
	return "https://music.youtube.com/search?q=" + EncodeQuery(FallbackQuery(title, artist))
}

func yandexSearchURL(title, artist string) string {
	return "https://music.yandex.com/search?text=" + EncodeQuery(FallbackQuery(title, artist))
}

// CleanStoreURL strips Apple's analytics parameter from a store URL.
func CleanStoreURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	q.Del("uo")
	u.RawQuery = q.Encode()
	return u.String()
}
