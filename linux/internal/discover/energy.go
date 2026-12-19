package discover

import (
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

// genreEnergy is ported from the Swift MixGenerator.Energy heuristic: Subsonic
// exposes no acoustic features, so energy is estimated from genre and title.
var genreEnergy = []struct {
	keyword string
	value   float64
}{
	// calm
	{"ambient", 0.10}, {"classical", 0.15}, {"acoustic", 0.20}, {"folk", 0.25},
	{"singer-songwriter", 0.25}, {"lo-fi", 0.20}, {"lofi", 0.20}, {"chill", 0.20},
	{"downtempo", 0.25}, {"new age", 0.15}, {"piano", 0.18}, {"ballad", 0.20},
	{"jazz", 0.30}, {"blues", 0.30}, {"bossa", 0.25}, {"soul", 0.35}, {"gospel", 0.35},
	{"shoegaze", 0.35}, {"slowcore", 0.20}, {"r&b", 0.40}, {"rnb", 0.40},
	// mid
	{"pop", 0.55}, {"indie", 0.50}, {"rock", 0.60}, {"alternative", 0.55},
	{"country", 0.45}, {"reggae", 0.45}, {"funk", 0.60}, {"disco", 0.65},
	{"soundtrack", 0.40}, {"world", 0.45},
	// high
	{"edm", 0.85}, {"house", 0.80}, {"techno", 0.85}, {"trance", 0.85},
	{"dance", 0.80}, {"electro", 0.75}, {"dubstep", 0.90}, {"drum and bass", 0.90},
	{"dnb", 0.90}, {"hip hop", 0.70}, {"hip-hop", 0.70}, {"rap", 0.70},
	{"trap", 0.75}, {"hardstyle", 0.95}, {"hardcore", 0.95}, {"metal", 0.85},
	{"punk", 0.80}, {"grime", 0.75}, {"breakbeat", 0.80}, {"garage", 0.75},
}

var highEnergyTitleMarkers = []string{
	"remix", "club mix", "club edit", "extended", "vip mix", "bootleg", "rework", "(club", "mashup",
}

var lowEnergyTitleMarkers = []string{
	"acoustic", "live", "unplugged", "instrumental", "stripped", "piano version", "slowed", "lullaby", "demo", "reprise",
}

// EnergyScoreForGenre estimates energy (0 = calm, 1 = high-energy) from a genre
// string alone, useful for UI balance indicators.
func EnergyScoreForGenre(genre string) float64 {
	lower := strings.ToLower(genre)
	if lower == "" {
		return 0.5
	}
	for _, entry := range genreEnergy {
		if strings.Contains(lower, entry.keyword) {
			return entry.value
		}
	}
	return 0.5
}

// EnergyScore estimates a song's perceived energy in [0, 1] from its genre and
// title, using the same keyword heuristic as the original Swift generator.
func EnergyScore(song subsonic.Song) float64 {
	value := EnergyScoreForGenre(song.Genre)
	title := strings.ToLower(song.Title)
	for _, marker := range highEnergyTitleMarkers {
		if strings.Contains(title, marker) {
			value += 0.20
			break
		}
	}
	for _, marker := range lowEnergyTitleMarkers {
		if strings.Contains(title, marker) {
			value -= 0.25
			break
		}
	}
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return value
}
