//go:build !windows

package desktop

import (
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
)

type rootObject struct {
	svc *Service
}

func (r *rootObject) Raise() *dbus.Error {
	return nil
}

func (r *rootObject) Quit() *dbus.Error {
	return nil
}

type playerObject struct {
	svc *Service
}

func (p *playerObject) Next() *dbus.Error {
	if p.svc.controls.Next != nil {
		p.svc.controls.Next()
	}
	return nil
}

func (p *playerObject) Previous() *dbus.Error {
	if p.svc.controls.Previous != nil {
		p.svc.controls.Previous()
	}
	return nil
}

func (p *playerObject) Pause() *dbus.Error {
	if p.svc.controls.Pause != nil {
		p.svc.controls.Pause()
	}
	return nil
}

func (p *playerObject) Play() *dbus.Error {
	if p.svc.controls.Play != nil {
		p.svc.controls.Play()
	}
	return nil
}

func (p *playerObject) PlayPause() *dbus.Error {
	if p.svc.controls.PlayPause != nil {
		p.svc.controls.PlayPause()
	}
	return nil
}

func (p *playerObject) Stop() *dbus.Error {
	if p.svc.controls.Stop != nil {
		p.svc.controls.Stop()
	}
	return nil
}

func (p *playerObject) SeekOffset(offset int64) *dbus.Error {
	if p.svc.controls.Seek != nil {
		p.svc.controls.Seek(offset / 1000)
	}
	return nil
}

func (p *playerObject) SetPosition(trackID dbus.ObjectPath, position int64) *dbus.Error {
	if p.svc.controls.SetPosition != nil {
		p.svc.controls.SetPosition(position / 1000)
	}
	return nil
}

func (p *playerObject) OpenUri(uri string) *dbus.Error {
	if p.svc.controls.OpenURI != nil {
		p.svc.controls.OpenURI(uri)
	}
	return nil
}

type propsObject struct {
	svc *Service
}

func (p *propsObject) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	all := p.svc.propsFor(iface)
	value, ok := all[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", []any{name})
	}
	return value, nil
}

func (p *propsObject) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	all := p.svc.propsFor(iface)
	if all == nil {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", []any{iface})
	}
	return all, nil
}

func (p *propsObject) Set(iface, name string, value dbus.Variant) *dbus.Error {
	if iface != playerInterface {
		return dbus.NewError("org.freedesktop.DBus.Error.PropertyReadOnly", []any{name})
	}
	switch name {
	case "Volume":
		volume, ok := value.Value().(float64)
		if !ok {
			return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{name})
		}
		p.svc.mu.Lock()
		p.svc.state.Volume = volume
		p.svc.mu.Unlock()
		if p.svc.controls.SetVolume != nil {
			p.svc.controls.SetVolume(volume)
		}
		return nil
	case "Shuffle":
		on, ok := value.Value().(bool)
		if !ok {
			return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{name})
		}
		p.svc.mu.Lock()
		p.svc.state.Shuffle = on
		p.svc.mu.Unlock()
		if p.svc.controls.SetShuffle != nil {
			p.svc.controls.SetShuffle(on)
		}
		return nil
	case "LoopStatus":
		status, ok := value.Value().(string)
		if !ok {
			return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{name})
		}
		p.svc.mu.Lock()
		p.svc.state.LoopStatus = status
		p.svc.mu.Unlock()
		if p.svc.controls.SetLoop != nil {
			p.svc.controls.SetLoop(status)
		}
		return nil
	default:
		return dbus.NewError("org.freedesktop.DBus.Error.PropertyReadOnly", []any{name})
	}
}

func (s *Service) propsFor(iface string) map[string]dbus.Variant {
	switch iface {
	case rootInterface:
		return map[string]dbus.Variant{
			"Identity":            dbus.MakeVariant("Aura Crossplatform"),
			"DesktopEntry":        dbus.MakeVariant("dev.noan.Aura.Crossplatform"),
			"SupportedUriSchemes": dbus.MakeVariant([]string{"http", "https", "file"}),
			"SupportedMimeTypes":  dbus.MakeVariant([]string{"audio/flac", "audio/mpeg", "audio/mp4", "audio/ogg"}),
			"CanQuit":             dbus.MakeVariant(false),
			"CanRaise":            dbus.MakeVariant(false),
			"HasTrackList":        dbus.MakeVariant(false),
		}
	case playerInterface:
		s.mu.Lock()
		st := s.state
		s.mu.Unlock()
		return playerPropsFor(st)
	default:
		return nil
	}
}

func playerPropsFor(st State) map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(playbackStatus(st)),
		"LoopStatus":     dbus.MakeVariant(st.LoopStatus),
		"Rate":           dbus.MakeVariant(1.0),
		"MinimumRate":    dbus.MakeVariant(1.0),
		"MaximumRate":    dbus.MakeVariant(1.0),
		"Shuffle":        dbus.MakeVariant(st.Shuffle),
		"Metadata":       dbus.MakeVariant(metadataFor(st)),
		"Volume":         dbus.MakeVariant(st.Volume),
		"Position":       dbus.MakeVariant(st.PositionMS * 1000),
		"CanGoNext":      dbus.MakeVariant(true),
		"CanGoPrevious":  dbus.MakeVariant(true),
		"CanPlay":        dbus.MakeVariant(true),
		"CanPause":       dbus.MakeVariant(true),
		"CanSeek":        dbus.MakeVariant(true),
		"CanControl":     dbus.MakeVariant(true),
	}
}

func metadataFor(st State) map[string]dbus.Variant {
	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(trackPath(st.Song)),
		"mpris:length":  dbus.MakeVariant(st.DurationMS * 1000),
	}
	if st.ArtURL != "" {
		meta["mpris:artUrl"] = dbus.MakeVariant(st.ArtURL)
	}
	if st.Song != nil {
		meta["xesam:title"] = dbus.MakeVariant(st.Song.Title)
		meta["xesam:artist"] = dbus.MakeVariant([]string{st.Song.Artist})
		if st.Song.Album != "" {
			meta["xesam:album"] = dbus.MakeVariant(st.Song.Album)
		}
	}
	return meta
}

func trackPath(song *subsonic.Song) dbus.ObjectPath {
	if song == nil || song.ID == "" {
		return dbus.ObjectPath("/dev/noan/aura/track/0")
	}
	var b strings.Builder
	b.WriteString("/dev/noan/aura/track/")
	for _, r := range song.ID {
		if (r >= 97 && r <= 122) || (r >= 65 && r <= 90) || (r >= 48 && r <= 57) || r == 95 {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return dbus.ObjectPath(b.String())
}
