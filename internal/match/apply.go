package match

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"go.uploadedlobster.com/mbtypes"
	mb "go.uploadedlobster.com/musicbrainzws2"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

var ErrShape = errors.New("the release has a different number of discs or tracks")

func Apply(r mb.Release, medium int, base intake.Preview) (intake.Preview, float64, error) {
	p := base
	p.Tracks = append([]intake.PreviewTrack(nil), base.Tracks...)

	var ours []int
	discOf := map[int][]int{}
	for i, t := range p.Tracks {
		if t.Number == 0 {
			continue
		}
		d := max(t.Disc, 1)
		if _, ok := discOf[d]; !ok {
			ours = append(ours, d)
		}
		discOf[d] = append(discOf[d], i)
	}
	sort.Ints(ours)

	var media []mb.Medium
	if medium > 0 {
		for _, m := range r.Media {
			if m.Position == medium {
				media = append(media, m)
			}
		}
	} else {
		media = audioMedia(r.Media)
	}
	if len(media) != len(ours) {
		return base, 0, ErrShape
	}

	drift := 0.0
	for di, d := range ours {
		idx := discOf[d]
		m := media[di]
		if len(m.Tracks) != len(idx) {
			return base, 0, fmt.Errorf("%w: disc %d has %d tracks here and %d on MusicBrainz", ErrShape, d, len(idx), len(m.Tracks))
		}
		sort.SliceStable(idx, func(a, b int) bool { return p.Tracks[idx[a]].Number < p.Tracks[idx[b]].Number })
		for ti, i := range idx {
			mt := m.Tracks[ti]
			t := &p.Tracks[i]
			if l := mt.Length.Seconds(); l > 0 && t.Duration > 0 {
				drift = math.Max(drift, math.Abs(l-t.Duration))
			}
			t.Title = mt.Title
			credit := mt.ArtistCredit
			if len(credit) == 0 {
				credit = mt.Recording.ArtistCredit
			}
			t.Artist = credit.String()
			t.MBArtistID = firstArtistID(credit)
			t.MBTrackID = string(mt.ID)
			t.MBRecordingID = string(mt.Recording.ID)
			if t.ISRC == "" && len(mt.Recording.ISRCs) > 0 {
				t.ISRC = string(mt.Recording.ISRCs[0])
			}
			t.Disc = m.Position
			t.Number = mt.Position
		}
	}

	p.Title = r.Title
	p.Artist = r.ArtistCredit.String()
	p.MBAlbumArtistID = firstArtistID(r.ArtistCredit)
	p.AlbumArtistSort = ""
	if len(r.ArtistCredit) == 1 {
		p.AlbumArtistSort = r.ArtistCredit[0].Artist.SortName
	}
	p.Edition = r.Disambiguation
	p.MBAlbumID = string(r.ID)
	p.Date = dateString(r.Date)
	p.Year = ""
	if r.Date.Year > 0 {
		p.Year = fmt.Sprintf("%04d", r.Date.Year)
	}
	p.Barcode = string(r.Barcode)
	p.Country = string(r.CountryCode)
	p.DiscTotal = len(audioMedia(r.Media))
	p.Discs = len(ours)
	p.Media = strings.Join(formats(media), ", ")
	if len(r.LabelInfo) > 0 {
		p.Label = r.LabelInfo[0].Label.Name
		p.CatalogNumber = r.LabelInfo[0].CatalogNumber
	}
	if g := r.ReleaseGroup; g != nil {
		p.MBReleaseGroupID = string(g.ID)
		p.OriginalDate = dateString(g.FirstReleaseDate)
		p.ReleaseType = strings.ToLower(g.PrimaryType)
		for _, t := range g.SecondaryTypes {
			switch strings.ToLower(t) {
			case "live", "compilation", "soundtrack", "remix", "demo":
				p.ReleaseType = strings.ToLower(t)
			}
		}
		if p.Year == "" && g.FirstReleaseDate.Year > 0 {
			p.Year = fmt.Sprintf("%04d", g.FirstReleaseDate.Year)
		}
	}
	if g := topGenre(r); g != "" {
		p.Genre = g
	}
	return p, drift, nil
}

func audioMedia(all []mb.Medium) []mb.Medium {
	var out []mb.Medium
	for _, m := range all {
		switch strings.ToLower(m.Format) {
		case "dvd-video", "blu-ray", "dvd":
			continue
		}
		if len(m.Tracks) > 0 {
			out = append(out, m)
		}
	}
	return out
}

func formats(media []mb.Medium) []string {
	var out []string
	for _, m := range media {
		if m.Format != "" {
			out = append(out, m.Format)
		}
	}
	return out
}

func firstArtistID(c mb.ArtistCredit) string {
	if len(c) == 0 {
		return ""
	}
	return string(c[0].Artist.ID)
}

func dateString(d mbtypes.PartialDate) string {
	switch {
	case d.Year == 0:
		return ""
	case d.Month == 0:
		return fmt.Sprintf("%04d", d.Year)
	case d.Day == 0:
		return fmt.Sprintf("%04d-%02d", d.Year, d.Month)
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

func topGenre(r mb.Release) string {
	genres := r.Genres
	if len(genres) == 0 && r.ReleaseGroup != nil {
		genres = r.ReleaseGroup.Genres
	}
	best, count := "", -1
	for _, g := range genres {
		if g.Count > count {
			best, count = g.Name, g.Count
		}
	}
	return titleCase(best)
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func summary(r mb.Release) *Release {
	s := &Release{
		ID: string(r.ID), Title: r.Title, Artist: r.ArtistCredit.String(), Date: dateString(r.Date),
		Country: string(r.CountryCode), Format: r.Media.String(), Barcode: string(r.Barcode),
		HasCover: r.CoverArtArchive.IsFront,
	}
	if len(r.LabelInfo) > 0 {
		s.Label = r.LabelInfo[0].Label.Name
	}
	if r.ReleaseGroup != nil {
		s.GroupID = string(r.ReleaseGroup.ID)
	}
	return s
}
