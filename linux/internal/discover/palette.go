package discover

import "crypto/sha256"

// palettes are curated triples (accent, secondary, background) that read well
// on both light and dark surfaces. The palette for a mix is chosen purely by
// hashing its stable key, so a mix keeps its colours across generations,
// servers and app launches.
var palettes = [][3]string{
	{"#E4572E", "#F2A65A", "#2B1B17"},
	{"#2E86AB", "#A23B72", "#F18F01"},
	{"#5B8E7D", "#BC4B51", "#F4E285"},
	{"#7B2CBF", "#C77DFF", "#240046"},
	{"#0077B6", "#00B4D8", "#90E0EF"},
	{"#D62828", "#F77F00", "#FCBF49"},
	{"#386641", "#6A994E", "#A7C957"},
	{"#3A0CA3", "#4361EE", "#4CC9F0"},
	{"#9B2226", "#AE2012", "#EE9B00"},
	{"#264653", "#2A9D8F", "#E9C46A"},
	{"#8338EC", "#3A86FF", "#FF006E"},
	{"#FF6B6B", "#4ECDC4", "#1A535C"},
}

// PaletteFor returns the stable three-colour palette for a key (typically a
// mix ID). Every blend touches no global state; identical keys yield identical
// palettes forever.
func PaletteFor(key string) [3]string {
	sum := sha256.Sum256([]byte("palette\x00" + key))
	index := int(sum[0]) % len(palettes)
	return palettes[index]
}
