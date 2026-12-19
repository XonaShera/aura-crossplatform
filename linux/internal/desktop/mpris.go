//go:build !windows

package desktop

import (
	"fmt"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

const (
	mprisPath       = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootInterface   = "org.mpris.MediaPlayer2"
	playerInterface = "org.mpris.MediaPlayer2.Player"
	propsInterface  = "org.freedesktop.DBus.Properties"
	mprisName       = "org.mpris.MediaPlayer2.aura"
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

type Service struct {
	conn       *dbus.Conn
	controls   Controls
	mu         sync.Mutex
	state      State
	root       *rootObject
	player     *playerObject
	props      *propsObject
	introspect *introspectObject
}

func Open(controls Controls) (*Service, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	reply, err := conn.RequestName(mprisName, dbus.NameFlagDoNotQueue)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return nil, fmt.Errorf("mpris: name %s is already owned", mprisName)
	}
	svc := &Service{
		conn:     conn,
		controls: controls,
		state:    State{Volume: 1, LoopStatus: "None"},
	}
	svc.root = &rootObject{svc: svc}
	svc.player = &playerObject{svc: svc}
	svc.props = &propsObject{svc: svc}
	svc.introspect = &introspectObject{}
	for _, export := range []struct {
		value any
		iface string
	}{
		{svc.root, rootInterface},
		{svc.player, playerInterface},
		{svc.props, propsInterface},
		{svc.introspect, "org.freedesktop.DBus.Introspectable"},
	} {
		var mapping map[string]string
		if export.iface == playerInterface {
			mapping = map[string]string{"SeekOffset": "Seek"}
		}
		if err := conn.ExportWithMap(export.value, mapping, mprisPath, export.iface); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return svc, nil
}

func (s *Service) Close() error {
	if s.conn == nil {
		return nil
	}
	_, _ = s.conn.ReleaseName(mprisName)
	return s.conn.Close()
}

func (s *Service) Update(next State) {
	if next.LoopStatus == "" {
		next.LoopStatus = "None"
	}
	s.mu.Lock()
	old := s.state
	s.state = next
	changed := map[string]dbus.Variant{}
	if playbackStatus(old) != playbackStatus(next) {
		changed["PlaybackStatus"] = dbus.MakeVariant(playbackStatus(next))
	}
	if !sameTrack(old.Song, next.Song) || old.DurationMS != next.DurationMS || old.ArtURL != next.ArtURL {
		changed["Metadata"] = dbus.MakeVariant(metadataFor(next))
	}
	if old.Volume != next.Volume {
		changed["Volume"] = dbus.MakeVariant(next.Volume)
	}
	if old.Shuffle != next.Shuffle {
		changed["Shuffle"] = dbus.MakeVariant(next.Shuffle)
	}
	if old.LoopStatus != next.LoopStatus {
		changed["LoopStatus"] = dbus.MakeVariant(next.LoopStatus)
	}
	s.mu.Unlock()
	if len(changed) == 0 {
		return
	}
	_ = s.conn.Emit(mprisPath, propsInterface+".PropertiesChanged", playerInterface, changed, []string{})
}

func playbackStatus(state State) string {
	if state.Stopped || state.Song == nil {
		return "Stopped"
	}
	if state.Playing {
		return "Playing"
	}
	return "Paused"
}

func sameTrack(a, b *subsonic.Song) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ID == b.ID
}
