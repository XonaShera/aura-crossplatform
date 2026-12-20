package subsonic

type Server struct {
	ID           string            `json:"id"`
	URL          string            `json:"url"`
	LocalURL     string            `json:"local_url,omitempty"`
	Username     string            `json:"username"`
	FriendlyName string            `json:"friendly_name"`
	Password     string            `json:"-"`
	APIKey       string            `json:"-"`
	Headers      map[string]string `json:"-"`
}

func trimTrailingSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func (s Server) BaseURL(useLocal bool) string {
	if useLocal && s.LocalURL != "" {
		return trimTrailingSlash(s.LocalURL)
	}
	return trimTrailingSlash(s.URL)
}

// ArtistRef is an OpenSubsonic artist credit (song/album `artists` array).
type ArtistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ReplayGainInfo struct {
	TrackGain float64 `json:"trackGain"`
	AlbumGain float64 `json:"albumGain"`
}

type GenreEntry struct {
	Value      string `json:"value"`
	SongCount  int    `json:"songCount"`
	AlbumCount int    `json:"albumCount"`
}

type MusicFolder struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type ScanStatus struct {
	Scanning bool  `json:"scanning"`
	Count    int64 `json:"count"`
}

type Song struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Album       string          `json:"album"`
	AlbumID     string          `json:"albumId"`
	Artist      string          `json:"artist"`
	ArtistID    string          `json:"artistId"`
	Artists     []ArtistRef     `json:"artists,omitempty"`
	Track       int             `json:"track"`
	DiscNumber  int             `json:"discNumber"`
	Year        int             `json:"year"`
	Genre       string          `json:"genre"`
	CoverArt    string          `json:"coverArt"`
	Duration    int             `json:"duration"`
	BitRate     int             `json:"bitRate"`
	Suffix      string          `json:"suffix"`
	ContentType string          `json:"contentType"`
	Size        int64           `json:"size"`
	Path        string          `json:"path"`
	PlayCount   int             `json:"playCount"`
	UserRating  int             `json:"userRating"`
	Starred     string          `json:"starred"`
	Created     string          `json:"created"`
	ReplayGain  *ReplayGainInfo `json:"replayGain,omitempty"`
	// PreviewURL is set for songs that stream a short catalogue preview rather
	// than a Subsonic track; it is never read from server JSON.
	PreviewURL string `json:"-"`
}

type Album struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Artist    string      `json:"artist"`
	ArtistID  string      `json:"artistId"`
	Artists   []ArtistRef `json:"artists,omitempty"`
	CoverArt  string      `json:"coverArt"`
	SongCount int         `json:"songCount"`
	Duration  int         `json:"duration"`
	Year      int         `json:"year"`
	Genre     string      `json:"genre"`
	Starred   string      `json:"starred"`
	Created   string      `json:"created"`
	PlayCount int         `json:"playCount"`
}

type Artist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CoverArt   string `json:"coverArt"`
	AlbumCount int    `json:"albumCount"`
	Starred    string `json:"starred"`
	PlayCount  int    `json:"playCount"`
}

type AlbumWithSongs struct {
	Album
	Songs []Song `json:"song"`
}

type ArtistWithAlbums struct {
	Artist
	Albums []Album `json:"album"`
}

type Playlist struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SongCount int    `json:"songCount"`
	Duration  int    `json:"duration"`
	CoverArt  string `json:"coverArt"`
	Owner     string `json:"owner"`
	Created   string `json:"created"`
	Changed   string `json:"changed"`
	Comment   string `json:"comment"`
	Public    bool   `json:"public"`
}

type PlaylistWithSongs struct {
	Playlist
	Entries []Song `json:"entry"`
}

type SearchResult3 struct {
	Artists []Artist `json:"artist"`
	Albums  []Album  `json:"album"`
	Songs   []Song   `json:"song"`
}

type Starred2 struct {
	Artists []Artist `json:"artist"`
	Albums  []Album  `json:"album"`
	Songs   []Song   `json:"song"`
}

type PlayQueue struct {
	Entries   []Song `json:"entry"`
	Current   string `json:"current"`
	Position  int64  `json:"position"`
	Changed   string `json:"changed"`
	ChangedBy string `json:"changedBy"`
}

type SubsonicError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *SubsonicError) Error() string {
	return e.Message
}
