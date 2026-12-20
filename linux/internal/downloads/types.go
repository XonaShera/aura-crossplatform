// Package downloads implements a persistent, resumable download queue for
// tracks stored inside a single directory (normally config.Paths.DownloadsDir).
package downloads

import (
	"errors"
	"net/http"
	"time"
)

// Status is the lifecycle state of a download job.
type Status string

const (
	StatusWaiting     Status = "waiting"
	StatusDownloading Status = "downloading"
	StatusPaused      Status = "paused"
	StatusCompleted   Status = "completed"
	StatusFailed      Status = "failed"
	StatusCancelled   Status = "cancelled"
)

var (
	// ErrNotFound is returned when an operation targets an unknown job ID.
	ErrNotFound = errors.New("downloads: not found")
	// ErrInvalidState is returned when an operation is not valid for the
	// job's current status.
	ErrInvalidState = errors.New("downloads: invalid state")
)

// Job describes one queued or completed download. Jobs are values: callers
// always receive copies, never pointers into manager state.
type Job struct {
	ID       string `json:"id"`
	SongID   string `json:"song_id,omitempty"`
	Title    string `json:"title"`
	Artist   string `json:"artist,omitempty"`
	Album    string `json:"album,omitempty"`
	CoverArt string `json:"cover_art,omitempty"`
	Duration int    `json:"duration,omitempty"`

	Status     Status  `json:"status"`
	Progress   float64 `json:"progress"`
	TotalBytes int64   `json:"total_bytes,omitempty"`
	DoneBytes  int64   `json:"done_bytes,omitempty"`
	Error      string  `json:"error,omitempty"`
	FilePath   string  `json:"file_path,omitempty"`
	Suffix     string  `json:"suffix,omitempty"`

	// Group/Tags/Source let callers associate queued jobs with an album,
	// playlist, or other batch.
	Group  string   `json:"group,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	Source string   `json:"source,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// EnqueueRequest is one entry for EnqueueBatch.
type EnqueueRequest struct {
	Job     Job
	URL     string
	Headers map[string]string
}

// Options configures a Manager. The zero value is usable: two concurrent
// downloads, no persistent HTTP timeout, automatic start.
type Options struct {
	// MaxConcurrent is the number of simultaneous transfers (default 2).
	MaxConcurrent int
	// HTTPClient is used for all transfers. Its Timeout is not modified and
	// cancellation is driven by request contexts. Defaults to a client with
	// no timeout.
	HTTPClient *http.Client
	// UserAgent is sent when the request headers do not set one.
	// Defaults to "Aura Crossplatform/1.0".
	UserAgent string
	// SpaceChecker optionally reports free bytes in dir. When both
	// SpaceChecker and MinFreeBytes (> 0) are set, a job fails before
	// starting if free space is below MinFreeBytes.
	SpaceChecker func(dir string) (int64, error)
	MinFreeBytes int64
	// DisableAutoStart requires an explicit Start() call. By default
	// NewManager starts the scheduler automatically.
	DisableAutoStart bool
}

// Stats summarizes the queue.
type Stats struct {
	Total       int
	Waiting     int
	Downloading int
	Paused      int
	Completed   int
	Failed      int
	Cancelled   int
	Active      int
	DoneBytes   int64
	TotalBytes  int64
}
