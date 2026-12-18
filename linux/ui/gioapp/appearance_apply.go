package gioapp

import "strings"

// coverSpec mirrors the Mac cover-size preference: a range for grids and an
// exact width for horizontal shelves, in dp.
type coverSpec struct {
	gridMin int
	gridMax int
	shelf   int
}

func coverSpecFor(mode string) coverSpec {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "small":
		return coverSpec{gridMin: 112, gridMax: 150, shelf: 132}
	case "medium":
		return coverSpec{gridMin: 148, gridMax: 210, shelf: 168}
	default:
		return coverSpec{gridMin: 208, gridMax: 290, shelf: 212}
	}
}

func homeSectionLabel(id string) string {
	switch id {
	case "upNext":
		return "Up Next"
	case "recentlyPlayed":
		return "Recently played"
	case "recentlyAdded":
		return "Recently added"
	case "frequentlyPlayed":
		return "Frequently played"
	case "randomAlbums":
		return "Random Albums"
	case "favoriteSongs":
		return "Favorite Songs"
	case "favoriteArtists":
		return "Favorite Artists"
	}
	return id
}
