package downloads

import (
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxBaseNameBytes = 150
	maxFileBytes     = 240
)

var audioExts = map[string]bool{
	"mp3": true, "flac": true, "ogg": true, "m4a": true, "opus": true,
	"wav": true, "aac": true, "wma": true, "mp4": true, "m4b": true,
	"alac": true, "aiff": true, "ape": true,
}

// sanitizeComponent turns an arbitrary metadata string into a single safe
// filename component: no path separators, no reserved characters, no control
// characters, no traversal sequences, and a bounded byte length.
func sanitizeComponent(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) {
			return '_'
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", ".")
	}
	s = strings.Trim(s, " .")
	return s
}

func truncateBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 0 {
		return ""
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	s = s[:cut]
	return strings.TrimRight(s, " .")
}

// sanitizeBaseName builds the "Artist - Title" (or "Title") part of the
// filename, falling back to SongID/ID and finally "track".
func sanitizeBaseName(job Job) string {
	title := sanitizeComponent(job.Title)
	if title == "" {
		title = sanitizeComponent(job.SongID)
	}
	if title == "" {
		title = sanitizeComponent(job.ID)
	}
	if title == "" {
		title = "track"
	}
	artist := sanitizeComponent(job.Artist)
	base := title
	if artist != "" && !strings.EqualFold(artist, title) {
		base = artist + " - " + title
	}
	base = sanitizeComponent(base)
	if base == "" {
		if fallback := sanitizeComponent(job.SongID); fallback != "" {
			base = fallback
		} else {
			base = "track"
		}
	}
	base = truncateBytes(base, maxBaseNameBytes)
	if base == "" || base == "." || base == ".." {
		base = "track"
	}
	return base
}

func normalizeExt(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimLeft(s, ".")
	if s == "" || len(s) > 8 {
		return ""
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return s
}

func extFromSuffix(suffix string) string {
	ext := normalizeExt(suffix)
	if ext == "" {
		return ""
	}
	if audioExts[ext] {
		return ext
	}
	// Non-standard suffix: still usable as a sanitized extension if it is
	// alphanumeric and short (normalizeExt already checked that).
	return ext
}

func extFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	ext := normalizeExt(path.Ext(u.Path))
	if ext == "" || !audioExts[ext] {
		return ""
	}
	return ext
}

func extFromContentType(ct string) string {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "audio/mpeg", "audio/mp3", "audio/mpeg3", "audio/x-mpeg-3":
		return "mp3"
	case "audio/flac", "audio/x-flac":
		return "flac"
	case "audio/ogg", "application/ogg", "audio/vorbis":
		return "ogg"
	case "audio/mp4", "audio/m4a", "audio/x-m4a":
		return "m4a"
	case "audio/opus":
		return "opus"
	case "audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave":
		return "wav"
	case "audio/aac", "audio/aacp":
		return "aac"
	case "audio/webm":
		return "webm"
	}
	return ""
}

// initialExt picks the extension before any HTTP response is seen.
func initialExt(job Job, rawURL string) (ext string, explicit bool) {
	if e := extFromSuffix(job.Suffix); e != "" {
		return e, true
	}
	if e := extFromURL(rawURL); e != "" {
		return e, true
	}
	return "mp3", false
}

// makeFilename keeps the final filename within filesystem limits.
func makeFilename(base, ext string) string {
	ext = normalizeExt(ext)
	if ext == "" {
		ext = "mp3"
	}
	suffix := "." + ext
	maxBase := maxFileBytes - len(suffix)
	if maxBase < 1 {
		maxBase = 1
	}
	if len(base) > maxBase {
		base = truncateBytes(base, maxBase)
	}
	if base == "" {
		base = "track"
	}
	name := base + suffix
	if len(filepath.Base(name)) > 255 {
		over := len(name) - 255
		base = truncateBytes(base, len(base)-over)
		if base == "" {
			base = "track"
		}
		name = base + suffix
	}
	return name
}
