//go:build windows

package desktop

import (
	"errors"

	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

type Controls struct {
	Play        func()
	Pause       func()
	PlayPause   func()
	Next        func()
	Previous    func()
	Stop        func()
	Seek        func(offsetMS int64)
	SetPosition func(posMS int64)
	SetVolume   func(volume float64)
	SetShuffle  func(on bool)
	SetLoop     func(status string)
	OpenURI     func(uri string)
}

type State struct {
	Song       *subsonic.Song
	Playing    bool
	Stopped    bool
	PositionMS int64
	DurationMS int64
	Volume     float64
	Shuffle    bool
	LoopStatus string
	ArtURL     string
}

// Service is a no-op stand-in for MPRIS on Windows.
type Service struct{}

func Open(controls Controls) (*Service, error) {
	return nil, errors.New("mpris: not supported on Windows")
}

func (s *Service) Close() error { return nil }

func (s *Service) Update(next State) {}
