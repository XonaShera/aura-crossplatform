package songlink

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQueryHelpers(t *testing.T) {
	if got := PrimaryArtist("Alesso & Zara Larsson"); got != "Alesso" {
		t.Fatalf("primary artist = %q", got)
	}
	if got := PrimaryArtist("Artist • Guest"); got != "Artist" {
		t.Fatalf("bullet primary artist = %q", got)
	}
	if got := PrimaryArtist("AC/DC"); got != "AC/DC" {
		t.Fatalf("slash artist = %q", got)
	}
	if got := CleanTitle("Song (feat. Guest)"); got != "Song" {
		t.Fatalf("clean title = %q", got)
	}
	if got := CleanTitle("Song (Live)"); got != "Song (Live)" {
		t.Fatalf("live title = %q", got)
	}
	if !ArtistMatches("Alesso & Zara Larsson", "Alesso") {
		t.Fatal("expected word-prefix artist match")
	}
	if ArtistMatches("Paul Simon", "Simon & Garfunkel") {
		t.Fatal("unexpected substring artist match")
	}
	if TitleScore("Song", "Song") != 1000 {
		t.Fatal("expected exact title score")
	}
	if TitleScore("Song (Remastered)", "Song") < 600 {
		t.Fatal("expected qualified title score")
	}
	if TitleScore("Different", "Song") != 0 {
		t.Fatal("unexpected title match")
	}
	if got := CleanStoreURL("https://music.apple.com/us/album/x/1?i=2&uo=4"); got != "https://music.apple.com/us/album/x/1?i=2" {
		t.Fatalf("clean store URL = %q", got)
	}
	if got := EncodeQuery("Simon & Garfunkel"); got != "Simon%20%26%20Garfunkel" {
		t.Fatalf("encoded query = %q", got)
	}
	if got := Fold("Don\u2019t Stop"); got != "don't stop" {
		t.Fatalf("folded = %q", got)
	}
}

func TestFetchLinksResolvesCatalogues(t *testing.T) {
	var gotITunesQuery, gotDeezerQuery string
	itunes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			http.NotFound(w, r)
			return
		}
		gotITunesQuery = r.URL.Query().Get("term")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resultCount": 2,
			"results": []map[string]any{
				{"trackId": 1, "trackName": "Other Song", "artistName": "Alesso", "trackViewUrl": "https://music.apple.com/other"},
				{"trackId": 99, "trackName": "Cool Song", "artistName": "Alesso & Zara Larsson", "trackViewUrl": "https://music.apple.com/us/album/x/99?i=99&uo=4"},
			},
		})
	}))
	defer itunes.Close()

	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			http.NotFound(w, r)
			return
		}
		gotDeezerQuery = r.URL.Query().Get("q")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": 7, "title": "Cool Song", "link": "https://www.deezer.com/track/7", "artist": map[string]any{"name": "Alesso"}},
			},
		})
	}))
	defer deezer.Close()

	svc := newServiceWithBases(itunes.Client(), itunes.URL, deezer.URL)
	links := svc.FetchLinks(context.Background(), "Cool Song (feat. Guest)", "Alesso • Zara Larsson")
	if links.PageURL != "https://song.link/i/99" {
		t.Fatalf("page URL = %q", links.PageURL)
	}
	if links.AppleMusic == nil || links.AppleMusic.URL != "https://music.apple.com/us/album/x/99?i=99" || links.AppleMusic.IsSearch {
		t.Fatalf("apple link = %#v", links.AppleMusic)
	}
	if links.Deezer == nil || links.Deezer.URL != "https://www.deezer.com/track/7" || links.Deezer.IsSearch {
		t.Fatalf("deezer link = %#v", links.Deezer)
	}
	if links.Spotify == nil || !links.Spotify.IsSearch || !strings.Contains(links.Spotify.URL, "open.spotify.com/search/") {
		t.Fatalf("spotify fallback = %#v", links.Spotify)
	}
	if links.YouTubeMusic == nil || !links.YouTubeMusic.IsSearch {
		t.Fatalf("youtube fallback = %#v", links.YouTubeMusic)
	}
	if links.Yandex == nil || !links.Yandex.IsSearch {
		t.Fatalf("yandex fallback = %#v", links.Yandex)
	}
	if !strings.Contains(gotITunesQuery, "Alesso Cool Song") {
		t.Fatalf("itunes query = %q", gotITunesQuery)
	}
	if !strings.Contains(gotDeezerQuery, "Cool Song") || !strings.Contains(gotDeezerQuery, "Alesso") {
		t.Fatalf("deezer query = %q", gotDeezerQuery)
	}

	// A second fetch uses the cache and does not hit either catalogue again.
	gotITunesQuery, gotDeezerQuery = "", ""
	again := svc.FetchLinks(context.Background(), "Cool Song (feat. Guest)", "Alesso • Zara Larsson")
	if gotITunesQuery != "" || gotDeezerQuery != "" {
		t.Fatalf("cached fetch hit network: itunes=%q deezer=%q", gotITunesQuery, gotDeezerQuery)
	}
	if again.PageURL != links.PageURL {
		t.Fatalf("cached result = %#v", again)
	}
}

func TestFetchLinksFallsBackToDeezerUniversal(t *testing.T) {
	itunes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"resultCount": 0, "results": []any{}})
	}))
	defer itunes.Close()
	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": 42, "title": "Song", "link": "https://www.deezer.com/track/42", "artist": map[string]any{"name": "Artist"}},
			},
		})
	}))
	defer deezer.Close()

	svc := newServiceWithBases(itunes.Client(), itunes.URL, deezer.URL)
	links := svc.FetchLinks(context.Background(), "Song", "Artist")
	if links.AppleMusic != nil {
		t.Fatalf("apple should be nil: %#v", links.AppleMusic)
	}
	if links.PageURL != "https://song.link/d/42" {
		t.Fatalf("page URL = %q", links.PageURL)
	}
}
