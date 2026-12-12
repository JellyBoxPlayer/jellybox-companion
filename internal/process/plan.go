package process

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"go.senan.xyz/taglib"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
)

type plan struct {
	target convert.Target
	track  intake.PreviewTrack
	rel    string
	tags   map[string][]string
}

func (w *worker) plan() (map[string][]plan, []string) {
	p := w.album.Preview
	tracksOnDisc := map[int]int{}
	maxNumber := 0
	for _, t := range p.Tracks {
		tracksOnDisc[max(t.Disc, 1)]++
		maxNumber = max(maxNumber, t.Number)
	}
	discs := len(tracksOnDisc)
	discTotal := max(discs, p.DiscTotal)
	l := w.o.Layout
	if l.File == "" {
		l = layout.Default()
	}
	q := layout.QualityOf(w.album, w.o.Convert)
	groups := map[string][]plan{}
	var order []string
	for _, t := range p.Tracks {
		info, _ := w.info(t.Source)
		target := w.o.Convert.For(info)
		ext := target.Ext(strings.ToLower(path.Ext(t.Source)))
		if _, seen := groups[t.Source]; !seen {
			order = append(order, t.Source)
		}
		groups[t.Source] = append(groups[t.Source], plan{
			target: target,
			track:  t,
			rel:    layout.TrackPath(l, p, q, t, discs, maxNumber, ext),
			tags:   w.tags(t, ext, tracksOnDisc[max(t.Disc, 1)], discTotal),
		})
	}
	for _, g := range groups {
		sort.SliceStable(g, func(i, j int) bool { return g[i].track.Start < g[j].track.Start })
	}
	return groups, order
}

func (w *worker) tags(t intake.PreviewTrack, ext string, trackTotal, discTotal int) map[string][]string {
	p := w.album.Preview
	artist := t.Artist
	if artist == "" {
		artist = p.Artist
	}
	date := p.Date
	if date == "" {
		date = p.Year
	}
	disc := max(t.Disc, 1)
	values := map[string]string{
		"TITLE": t.Title, "ARTIST": artist, "ALBUM": p.Title, "ALBUMARTIST": p.Artist, "ALBUMARTISTSORT": p.AlbumArtistSort,
		"DATE": date, "ORIGINALDATE": p.OriginalDate, "GENRE": p.Genre, "COMPOSER": t.Composer, "ISRC": t.ISRC,
		"BARCODE": p.Barcode, "LABEL": p.Label, "CATALOGNUMBER": p.CatalogNumber, "RELEASECOUNTRY": p.Country,
		"RELEASETYPE": p.ReleaseType, "MEDIA": p.Media,
		"MUSICBRAINZ_ALBUMID": p.MBAlbumID, "MUSICBRAINZ_RELEASEGROUPID": p.MBReleaseGroupID,
		"MUSICBRAINZ_ALBUMARTISTID": p.MBAlbumArtistID, "MUSICBRAINZ_ARTISTID": t.MBArtistID,
		"MUSICBRAINZ_TRACKID": t.MBRecordingID, "MUSICBRAINZ_RELEASETRACKID": t.MBTrackID,
	}
	if xiph(ext) {
		values["TRACKNUMBER"], values["TRACKTOTAL"] = strconv.Itoa(t.Number), strconv.Itoa(trackTotal)
		values["DISCNUMBER"], values["DISCTOTAL"] = strconv.Itoa(disc), strconv.Itoa(discTotal)
	} else {
		values["TRACKNUMBER"] = fmt.Sprintf("%d/%d", t.Number, trackTotal)
		values["DISCNUMBER"] = fmt.Sprintf("%d/%d", disc, discTotal)
	}
	out := map[string][]string{}
	for k, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out[k] = []string{v}
		}
	}
	return out
}

func xiph(ext string) bool {
	return ext == ".flac" || ext == ".ogg" || ext == ".opus"
}

func (w *worker) finish(p plan) error {
	dst := w.out(p.rel)
	if err := taglib.WriteTags(dst, p.tags, 0); err != nil {
		return fmt.Errorf("tags could not be written to track %d: %w", p.track.Number, err)
	}
	if len(w.coverData) > 0 {
		if err := taglib.WriteImage(dst, w.coverData); err != nil {
			return fmt.Errorf("the cover could not be embedded in track %d: %w", p.track.Number, err)
		}
	}
	w.result.Files = append(w.result.Files, p.rel)
	w.done += max(p.track.Duration, 1)
	if w.total > 0 {
		w.o.Progress(min(w.done/w.total, 1))
	}
	return nil
}
