// Package discover generates personal "Made For You" mixes purely from the
// locally prefetched Subsonic library. It performs no network calls and depends
// only on internal/subsonic and the standard library, so it can be used from
// appcore or the UI without pulling in either.
//
// Generation is deterministic: the same Input always produces the same output.
// Pseudo-randomness comes from hashing (seed, mix ID, song key), never from a
// global random source, which keeps mixes stable across restarts while still
// changing when the server seed or the time of day changes.
package discover

import (
	"strings"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// MixKind identifies what a mix is organised around.
type MixKind string

const (
	KindTime          MixKind = "time"
	KindMood          MixKind = "mood"
	KindGenre         MixKind = "genre"
	KindDiscovery     MixKind = "discovery"
	KindRetrospective MixKind = "retrospective"
)

// DiscoveryMaxPerArtist caps how many songs by one artist a discovery mix may
// contain, keeping it varied.
const DiscoveryMaxPerArtist = 2

// Mix is one generated, savable playlist. Songs are unique by ID within a mix.
// The UI can show Mix.Title/Mix.Subtitle and pick visual accents from Palette
// or Accent; CoverArt/CollageCoverArts fall back to song covers when empty.
type Mix struct {
	ID               string          `json:"id"`
	Kind             MixKind         `json:"kind"`
	Title            string          `json:"title"`
	Subtitle         string          `json:"subtitle"`
	Category         string          `json:"category"`
	TemplateSeed     string          `json:"templateSeed,omitempty"`
	Songs            []subsonic.Song `json:"songs"`
	SongCount        int             `json:"songCount"`
	DurationSeconds  int             `json:"durationSeconds"`
	CoverSongID      string          `json:"coverSongId,omitempty"`
	CoverArt         string          `json:"coverArt,omitempty"`
	CollageCoverArts []string        `json:"collageCoverArts,omitempty"`
	Palette          [3]string       `json:"palette"`
	Accent           string          `json:"accent"`
}

// Empty reports whether the mix has no songs.
func (m Mix) Empty() bool { return len(m.Songs) == 0 }

// ContainsSong reports whether the mix contains a song with the given ID.
func (m Mix) ContainsSong(id string) bool {
	if id == "" {
		return false
	}
	for _, song := range m.Songs {
		if song.ID == id {
			return true
		}
	}
	return false
}

// Preferences controls which mixes are generated, which genres are used, and
// how many songs each mix holds. The zero value is treated the same as
// DefaultPreferences so callers can omit Preferences when they want defaults.
type Preferences struct {
	EnabledTime      bool
	EnabledMood      bool
	EnabledGenre     bool
	EnabledDiscovery bool
	ManualGenres     []string
	ExcludedGenres   []string
	DisabledMoods    []string
	Size             int
}

// DefaultPreferences matches the original app defaults: every mix family on,
// no manual/excluded genres, 50 songs per mix.
func DefaultPreferences() Preferences {
	return Preferences{
		EnabledTime:      true,
		EnabledMood:      true,
		EnabledGenre:     true,
		EnabledDiscovery: true,
		Size:             50,
	}
}

// Normalize returns a copy with Size clamped to [25, 100] (0 becomes 50) and
// genre lists trimmed/deduplicated. A completely zero Preferences uses
// DefaultPreferences.
func (p Preferences) Normalize() Preferences {
	zero := !p.EnabledTime && !p.EnabledMood && !p.EnabledGenre && !p.EnabledDiscovery &&
		len(p.ManualGenres) == 0 && len(p.ExcludedGenres) == 0 && len(p.DisabledMoods) == 0 && p.Size == 0
	if zero {
		p = DefaultPreferences()
	}
	switch {
	case p.Size <= 0:
		p.Size = 50
	case p.Size < 25:
		p.Size = 25
	case p.Size > 100:
		p.Size = 100
	}
	p.ManualGenres = dedupeGenreList(p.ManualGenres)
	p.ExcludedGenres = dedupeGenreList(p.ExcludedGenres)
	p.DisabledMoods = normalizeMoodList(p.DisabledMoods)
	return p
}

func normalizeMoodList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func dedupeGenreList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Input is everything Generate needs: the prefetched library, preferences,
// the current time (for the time-of-day mix) and an optional stable seed
// (typically the server ID). Album lists are optional enrichments; songs remain
// the primary source and generation works without any albums.
type Input struct {
	Songs          []subsonic.Song
	Preferences    Preferences
	Now            time.Time
	Seed           string
	NewestAlbums   []subsonic.Album
	RecentAlbums   []subsonic.Album
	FrequentAlbums []subsonic.Album
}

// Snapshot is a convenience wrapper around one generation run for UI state.
type Snapshot struct {
	GeneratedAt time.Time `json:"generatedAt"`
	Seed        string    `json:"seed"`
	Mixes       []Mix     `json:"mixes"`
}
