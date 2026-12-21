package gioapp

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/subsonic"
	"github.com/noanGit/aura-crossplatform/linux/ui/i18n"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
)

type trackInfoRow struct {
	Label string
	Value string
	Wrap  bool
}

type trackInfoGroup struct {
	Title       string
	Rows        []trackInfoRow
	Rating      bool
	RatingValue int
}

func (u *UI) openTrackInfoModal(song subsonic.Song) {
	if song.ID == "" && strings.TrimSpace(song.Title) == "" {
		return
	}
	u.trackMenuOpen = false
	u.albumMenuOpen = false
	u.artistMenuOpen = false
	u.serverMenuOpen = false
	u.tunerOpen = false
	u.closePlaylistModals()
	u.trackInfoSong = song
	u.trackInfoOpen = true
	if u.scrolls != nil {
		if st := u.scrolls["trackinfo:scroll"]; st != nil {
			st.offset = 0
			st.target = 0
		}
	}
	if u.scrollRequests != nil {
		u.scrollRequests["trackinfo:scroll"] = 0
	}
	if u.core != nil {
		u.core.GetTrackInfo(song)
	}
}

func (u *UI) closeTrackInfoModal() {
	u.trackInfoOpen = false
	u.trackInfoSong = subsonic.Song{}
}

func (u *UI) currentTrackInfoSong(snap appcore.Snapshot) subsonic.Song {
	song := u.trackInfoSong
	info := snap.TrackInfo
	if info.SongID == song.ID && info.Song.ID != "" {
		return info.Song
	}
	return song
}

func trackInfoArtistValue(song subsonic.Song) string {
	names := make([]string, 0, len(song.Artists))
	for _, artist := range song.Artists {
		name := strings.TrimSpace(artist.Name)
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		return strings.Join(names, "; ")
	}
	return strings.TrimSpace(song.Artist)
}

func trackInfoPlaybackFormat(song subsonic.Song, snap appcore.Snapshot) string {
	suffix := strings.ToLower(strings.TrimSpace(song.Suffix))
	if suffix == "" {
		return ""
	}
	upper := strings.ToUpper(suffix)
	switch suffix {
	case "ogg", "opus", "wma":
		return i18n.Tf("MP3 (Auto-transcoded from %s)", upper)
	case "flac", "alac":
		if snap.Cfg.MaxBitRate > 0 && !strings.EqualFold(strings.TrimSpace(snap.Cfg.StreamQuality), "lossless") {
			return i18n.Tf("MP3 %d kbps (Transcoded from %s)", snap.Cfg.MaxBitRate, upper)
		}
		return i18n.Tf("%s (Original)", upper)
	default:
		return i18n.Tf("%s (Original)", upper)
	}
}

// buildTrackInfoGroups mirrors the original Aura "Song Info" sheet: track
// metadata, rating, how the server streams it, the original file, and IDs.
func buildTrackInfoGroups(song subsonic.Song, snap appcore.Snapshot) []trackInfoGroup {
	title := strings.TrimSpace(song.Title)
	if title == "" {
		title = i18n.T("Unknown title")
	}
	artist := trackInfoArtistValue(song)
	if artist == "" {
		artist = i18n.T("Unknown artist")
	}
	album := strings.TrimSpace(song.Album)
	if album == "" {
		album = i18n.T("Unknown album")
	}
	duration := "—"
	if song.Duration > 0 {
		duration = formatDuration(song.Duration)
	}
	trackRows := []trackInfoRow{
		{Label: "Title", Value: title},
		{Label: "Artist", Value: artist},
		{Label: "Album", Value: album},
	}
	if song.Track > 0 {
		trackRows = append(trackRows, trackInfoRow{Label: "Track #", Value: strconv.Itoa(song.Track)})
	}
	if song.DiscNumber > 0 {
		trackRows = append(trackRows, trackInfoRow{Label: "Disc #", Value: strconv.Itoa(song.DiscNumber)})
	}
	if song.Year > 0 {
		trackRows = append(trackRows, trackInfoRow{Label: "Year", Value: strconv.Itoa(song.Year)})
	}
	if genre := strings.TrimSpace(song.Genre); genre != "" {
		trackRows = append(trackRows, trackInfoRow{Label: "Genre", Value: genre})
	}
	trackRows = append(trackRows, trackInfoRow{Label: "Duration", Value: duration})
	if song.PlayCount > 0 {
		trackRows = append(trackRows, trackInfoRow{Label: "Play Count", Value: strconv.Itoa(song.PlayCount)})
	}

	rating := song.UserRating
	if v, ok := snap.Ratings[song.ID]; ok {
		rating = v
	}
	if rating < 0 {
		rating = 0
	}
	if rating > 5 {
		rating = 5
	}

	groups := []trackInfoGroup{
		{Title: "Track Info", Rows: trackRows},
		{Title: "Rating", Rating: true, RatingValue: rating},
	}
	if format := trackInfoPlaybackFormat(song, snap); format != "" {
		groups = append(groups, trackInfoGroup{
			Title: "Currently Playing As",
			Rows:  []trackInfoRow{{Label: "Format", Value: format}},
		})
	}

	suffix := strings.ToUpper(strings.TrimSpace(song.Suffix))
	var fileRows []trackInfoRow
	if song.BitRate > 0 {
		fileRows = append(fileRows, trackInfoRow{Label: "Bitrate", Value: fmt.Sprintf("%d kbps", song.BitRate)})
	}
	if suffix != "" {
		fileRows = append(fileRows, trackInfoRow{Label: "Format", Value: suffix})
	}
	if contentType := strings.TrimSpace(song.ContentType); contentType != "" {
		fileRows = append(fileRows, trackInfoRow{Label: "Content Type", Value: contentType})
	}
	if song.Size > 0 {
		fileRows = append(fileRows, trackInfoRow{Label: "File Size", Value: formatBytes(song.Size)})
	}
	if path := strings.TrimSpace(song.Path); path != "" {
		fileRows = append(fileRows, trackInfoRow{Label: "Path", Value: path, Wrap: true})
	}
	if len(fileRows) > 0 {
		groups = append(groups, trackInfoGroup{Title: "Original File", Rows: fileRows})
	}

	var idRows []trackInfoRow
	if song.ID != "" {
		idRows = append(idRows, trackInfoRow{Label: "Song ID", Value: song.ID})
	}
	if song.AlbumID != "" {
		idRows = append(idRows, trackInfoRow{Label: "Album ID", Value: song.AlbumID})
	}
	if song.ArtistID != "" {
		idRows = append(idRows, trackInfoRow{Label: "Artist ID", Value: song.ArtistID})
	}
	if len(idRows) > 0 {
		groups = append(groups, trackInfoGroup{Title: "IDs", Rows: idRows})
	}
	return groups
}

func (u *UI) drawTrackInfoModal(gtx layout.Context, snap appcore.Snapshot, th uiTheme, W, H int) {
	if !u.trackInfoOpen {
		return
	}
	song := u.currentTrackInfoSong(snap)
	u.drawScrim(gtx, W, H, 0.55)
	u.drawModalBackdrop(gtx, "trackinfo:backdrop", W, H, func() { u.closeTrackInfoModal() })

	pw := gtx.Dp(unit.Dp(500))
	ph := gtx.Dp(unit.Dp(620))
	rect := modalRect(W, H, pw, ph)
	u.modalPanel(gtx, "trackinfo:panel", rect, func(pg layout.Context) {
		pw, ph := rect.Dx(), rect.Dy()
		pad := pg.Dp(unit.Dp(22))
		bottomPad := pg.Dp(unit.Dp(16))
		u.drawTextFlow(pg, pad, pad, pw-2*pad, i18n.T("Track Info"), textOptions{size: 26, color: colText, heading: true, bold: true})

		title := strings.TrimSpace(song.Title)
		if title == "" {
			title = i18n.T("Unknown title")
		}
		artist := trackInfoArtistValue(song)
		if artist == "" {
			artist = i18n.T("Unknown artist")
		}
		headerY := pad + pg.Dp(unit.Dp(40))
		coverSize := pg.Dp(unit.Dp(64))
		if pw < pg.Dp(unit.Dp(360)) {
			coverSize = pg.Dp(unit.Dp(48))
		}
		withRect(pg, image.Rect(pad, headerY, pad+coverSize, headerY+coverSize), func(cg layout.Context) layout.Dimensions {
			coverID := appcore.CoverIDForSong(song)
			u.drawCover(cg, title, song.ID, coverID, coverSize, cg.Dp(unit.Dp(8)))
			return layout.Dimensions{Size: image.Pt(coverSize, coverSize)}
		})
		textX := pad + coverSize + pg.Dp(unit.Dp(14))
		textRight := pw - pad
		if textRight < textX+40 {
			textRight = textX + 40
		}
		u.drawTextRow(pg, image.Rect(textX, headerY+pg.Dp(unit.Dp(4)), textRight, headerY+pg.Dp(unit.Dp(28))), title, textOptions{size: 17, color: colText, bold: true})
		u.drawTextRow(pg, image.Rect(textX, headerY+pg.Dp(unit.Dp(29)), textRight, headerY+pg.Dp(unit.Dp(50))), artist, textOptions{size: 13, color: colTextDim})

		dividerY := headerY + coverSize + pg.Dp(unit.Dp(14))
		fillRect(pg, image.Rect(pad, dividerY, pw-pad, dividerY+1), surfaceA(0x14))
		bodyTop := dividerY + pg.Dp(unit.Dp(10))
		btnH := pg.Dp(unit.Dp(36))
		footerY := ph - bottomPad - btnH
		bodyBottom := footerY - pg.Dp(unit.Dp(10))

		if bodyBottom > bodyTop {
			bodyRect := image.Rect(pad, bodyTop, pw-pad, bodyBottom)
			withRect(pg, bodyRect, func(bg layout.Context) layout.Dimensions {
				u.scrollArea(bg, "trackinfo:scroll", func(cg layout.Context) layout.Dimensions {
					return u.drawTrackInfoGroups(cg, song, snap, th)
				})
				return layout.Dimensions{Size: bodyRect.Size()}
			})
		}

		closeW := pg.Dp(unit.Dp(96))
		if maxW := pw - 2*pad; closeW > maxW {
			closeW = maxW
		}
		if closeW > 0 {
			closeX := pw - pad - closeW
			withRect(pg, image.Rect(closeX, footerY, closeX+closeW, footerY+btnH), func(bg layout.Context) layout.Dimensions {
				u.button(bg, "trackinfo:close", buttonSpec{Label: i18n.T("Close"), W: closeW, H: btnH, Accent: true}, th, func() {
					u.closeTrackInfoModal()
				})
				return layout.Dimensions{Size: image.Pt(closeW, btnH)}
			})
			if snap.TrackInfo.Loading && snap.TrackInfo.SongID == song.ID {
				loadingW := closeX - pad - pg.Dp(unit.Dp(10))
				if loadingW > pg.Dp(unit.Dp(60)) {
					u.drawTextRow(pg, image.Rect(pad, footerY, pad+loadingW, footerY+btnH), i18n.T("Loading server details…"), textOptions{size: 11, color: colMuted})
				}
			}
		}
	})
}

func (u *UI) drawTrackInfoGroups(cg layout.Context, song subsonic.Song, snap appcore.Snapshot, th uiTheme) layout.Dimensions {
	cw := cg.Constraints.Max.X
	if cw <= 0 {
		cw = cg.Constraints.Min.X
	}
	if cw <= 0 {
		cw = 300
	}
	groups := buildTrackInfoGroups(song, snap)
	secH := cg.Dp(unit.Dp(24))
	groupGap := cg.Dp(unit.Dp(12))
	rowH := cg.Dp(unit.Dp(30))
	wrapRowH := cg.Dp(unit.Dp(46))
	ratingRowH := cg.Dp(unit.Dp(34))
	gap := cg.Dp(unit.Dp(12))

	labelW := cw * 38 / 100
	if maxL := cg.Dp(unit.Dp(150)); labelW > maxL {
		labelW = maxL
	}
	if minL := cg.Dp(unit.Dp(72)); labelW < minL {
		labelW = minL
	}
	if maxL := cw - cg.Dp(unit.Dp(64)); labelW > maxL {
		labelW = maxL
	}
	if labelW < 0 {
		labelW = 0
	}
	valueX := labelW + gap
	if valueX > cw {
		valueX = cw
	}

	y := 0
	for gi, group := range groups {
		if gi > 0 {
			y += groupGap
		}
		u.drawTextRow(cg, image.Rect(0, y, cw, y+secH), strings.ToUpper(i18n.T(group.Title)), textOptions{size: 10, color: colFaint, bold: true})
		y += secH
		if group.Rating {
			box := cg.Dp(unit.Dp(30))
			if box*5 > cw*8/10 {
				box = cw * 8 / 10 / 5
			}
			if box < cg.Dp(unit.Dp(16)) {
				box = cg.Dp(unit.Dp(16))
			}
			startX := (cw - box*5) / 2
			if startX < 0 {
				startX = 0
			}
			ratingY := y + (ratingRowH-box)/2
			starR := box/2 - cg.Dp(unit.Dp(3))
			if starR < 3 {
				starR = 3
			}
			ratingValue := group.RatingValue
			for star := 1; star <= 5; star++ {
				s := star
				sr := image.Rect(startX+(s-1)*box, ratingY, startX+s*box, ratingY+box)
				withRect(cg, sr, func(sg layout.Context) layout.Dimensions {
					rw, rh := sr.Dx(), sr.Dy()
					_, c := u.clickable(sg, fmt.Sprintf("trackinfo:rating:%d", s), func(dg layout.Context) layout.Dimensions {
						center := image.Pt(rw/2, rh/2)
						col := surfaceA(0x55)
						if s <= ratingValue {
							col = th.accent
						}
						drawStar(dg, center, starR, col)
						return layout.Dimensions{Size: image.Pt(rw, rh)}
					}, func(dg layout.Context, sz image.Point, c *clickArea) {
						fillHoverRRect(dg, image.Rectangle{Max: sz}, sz.Y/2, hoverA(0x0C), c.hoverT())
					})
					if c.clicked && u.core != nil && song.ID != "" {
						newRating := s
						if s == ratingValue {
							newRating = 0
						}
						u.core.SetSongRating(song, newRating)
					}
					return layout.Dimensions{Size: image.Pt(rw, rh)}
				})
			}
			y += ratingRowH
			continue
		}
		for _, row := range group.Rows {
			rh := rowH
			if row.Wrap {
				rh = wrapRowH
			}
			label := i18n.T(row.Label)
			u.drawTextRow(cg, image.Rect(0, y, labelW, y+rh), label, textOptions{size: 12, color: colTextDim})
			if row.Wrap {
				valTop := y + cg.Dp(unit.Dp(3))
				valBottom := y + rh - cg.Dp(unit.Dp(1))
				if valBottom > valTop && valueX < cw {
					u.drawTextRect(cg, image.Rect(valueX, valTop, cw, valBottom), row.Value, textOptions{
						size: 13, color: colText, wrapWords: true, maxLines: 2, align: text.Start,
					})
				}
			} else if valueX < cw {
				u.drawTextRow(cg, image.Rect(valueX, y, cw, y+rh), row.Value, textOptions{size: 13, color: colText, align: text.End})
			}
			y += rh
		}
	}
	return layout.Dimensions{Size: image.Pt(cw, y+cg.Dp(unit.Dp(4)))}
}
