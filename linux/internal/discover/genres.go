package discover

import (
	"strings"
	"unicode"
)

// NormalizeGenres splits a Subsonic genre tag ("Pop; Christmas", "Rock, Indie")
// into trimmed, de-duplicated genre names preserving their original spelling.
func NormalizeGenres(genre string) []string {
	if strings.TrimSpace(genre) == "" {
		return nil
	}
	parts := strings.FieldsFunc(genre, func(r rune) bool {
		switch r {
		case ';', ',', '/', '|':
			return true
		}
		return false
	})
	if len(parts) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// IsExcludedGenre reports whether any genre name in genre (a tag may hold
// several, e.g. "Pop; Christmas") is listed in excluded. Matching is
// case-insensitive and ignores surrounding whitespace.
func IsExcludedGenre(genre string, excluded []string) bool {
	if strings.TrimSpace(genre) == "" || len(excluded) == 0 {
		return false
	}
	set := make(map[string]struct{}, len(excluded))
	for _, raw := range excluded {
		for _, token := range NormalizeGenres(raw) {
			set[strings.ToLower(token)] = struct{}{}
		}
	}
	if len(set) == 0 {
		return false
	}
	if _, ok := set[strings.ToLower(strings.TrimSpace(genre))]; ok {
		return true
	}
	for _, token := range NormalizeGenres(genre) {
		if _, ok := set[strings.ToLower(token)]; ok {
			return true
		}
	}
	return false
}

// genrePhrase normalises a genre/tag for phrase matching: lowercased, with
// hyphens/underscores treated as spaces and runs of whitespace collapsed.
func genrePhrase(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	lower = strings.NewReplacer("-", " ", "_", " ", "\u2013", " ", "\u2014", " ").Replace(lower)
	return strings.Join(strings.Fields(lower), " ")
}

// containsPhrase reports whether needle appears as whole words inside haystack.
// "rap" does not match "trap", while "hip hop" matches "hip-hop".
func containsPhrase(haystack, needle string) bool {
	h := genrePhrase(haystack)
	n := genrePhrase(needle)
	if h == "" || n == "" {
		return false
	}
	return strings.Contains(" "+h+" ", " "+n+" ")
}

// songMatchesGenre reports whether a song's genre tag refers to target.
func songMatchesGenre(songGenre, target string) bool {
	if strings.TrimSpace(songGenre) == "" || strings.TrimSpace(target) == "" {
		return false
	}
	for _, token := range NormalizeGenres(songGenre) {
		if containsPhrase(token, target) {
			return true
		}
	}
	return containsPhrase(songGenre, target)
}

// genreSlug builds a stable URL/ID-friendly slug for a genre name.
func genreSlug(genre string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(genre)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "unknown"
	}
	return slug
}
