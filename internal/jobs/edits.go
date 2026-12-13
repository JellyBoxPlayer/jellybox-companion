package jobs

import (
	"context"
	"regexp"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
)

type Edits struct {
	Title  *string           `json:"title,omitempty"`
	Artist *string           `json:"artist,omitempty"`
	Year   *string           `json:"year,omitempty"`
	Genre  *string           `json:"genre,omitempty"`
	Tracks map[int]TrackEdit `json:"tracks,omitempty"`
}

type TrackEdit struct {
	Title  *string `json:"title,omitempty"`
	Artist *string `json:"artist,omitempty"`
}

type AlbumFields struct {
	Title  string        `json:"title"`
	Artist string        `json:"artist"`
	Year   string        `json:"year"`
	Genre  string        `json:"genre"`
	Tracks []TrackFields `json:"tracks"`
}

type TrackFields struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

var yearPattern = regexp.MustCompile(`^\d{4}$`)

func (a Album) base() intake.Preview {
	if a.UseMatch && a.Match != nil && a.Match.Preview != nil {
		return *a.Match.Preview
	}
	return a.Album.Preview
}

func (a Album) Effective() intake.Album {
	out := a.Album
	p := a.base()
	p.Tracks = append([]intake.PreviewTrack(nil), p.Tracks...)
	if e := a.Edits; e != nil {
		if e.Title != nil {
			p.Title = *e.Title
		}
		if e.Artist != nil {
			if p.Artist != *e.Artist {
				p.MBAlbumArtistID = ""
			}
			p.Artist = *e.Artist
		}
		if e.Year != nil && *e.Year != p.Year {
			p.Year, p.Date = *e.Year, *e.Year
		}
		if e.Genre != nil {
			p.Genre = *e.Genre
		}
		for i, te := range e.Tracks {
			if i < 0 || i >= len(p.Tracks) {
				continue
			}
			if te.Title != nil {
				p.Tracks[i].Title = *te.Title
			}
			if te.Artist != nil {
				if p.Tracks[i].Artist != *te.Artist {
					p.Tracks[i].MBArtistID = ""
				}
				p.Tracks[i].Artist = *te.Artist
			}
		}
	}
	if a.Single != nil {
		switch {
		case *a.Single:
			p.ReleaseType = "single"
		case layout.IsSingle(p):
			p.ReleaseType = ""
		}
	}
	out.Preview = p
	return out
}

func diff(edited, base string) *string {
	edited = strings.TrimSpace(edited)
	if edited == base {
		return nil
	}
	return &edited
}

func (m *Manager) Edit(ctx context.Context, id string, index int, f AlbumFields) (*Job, error) {
	f.Year = strings.TrimSpace(f.Year)
	if f.Year != "" && !yearPattern.MatchString(f.Year) {
		return nil, ErrBadYear
	}
	if strings.TrimSpace(f.Title) == "" || strings.TrimSpace(f.Artist) == "" {
		return nil, ErrEmptyField
	}
	return m.editAndRecheck(ctx, id, index, func(a *Album) error {
		base := a.base()
		if len(f.Tracks) != len(base.Tracks) {
			return ErrTrackCount
		}
		e := &Edits{Title: diff(f.Title, base.Title), Artist: diff(f.Artist, base.Artist), Year: diff(f.Year, base.Year), Genre: diff(f.Genre, base.Genre)}
		for i, t := range f.Tracks {
			te := TrackEdit{Title: diff(t.Title, base.Tracks[i].Title), Artist: diff(t.Artist, base.Tracks[i].Artist)}
			if te.Title != nil || te.Artist != nil {
				if e.Tracks == nil {
					e.Tracks = map[int]TrackEdit{}
				}
				e.Tracks[i] = te
			}
		}
		if e.Title == nil && e.Artist == nil && e.Year == nil && e.Genre == nil && e.Tracks == nil {
			e = nil
		}
		a.Edits = e
		return nil
	})
}

func (m *Manager) ResetEdits(ctx context.Context, id string, index int) (*Job, error) {
	return m.editAndRecheck(ctx, id, index, func(a *Album) error {
		a.Edits = nil
		return nil
	})
}

func (m *Manager) SetSingle(ctx context.Context, id string, index int, single bool) (*Job, error) {
	return m.editAndRecheck(ctx, id, index, func(a *Album) error {
		a.Single = &single
		return nil
	})
}

func (m *Manager) SetEncoding(ctx context.Context, id string, index int, encoding string) (*Job, error) {
	rematch := false
	j, err := m.editAlbum(ctx, id, index, func(a *Album) error {
		if a.Cue == "" || a.Sheet == nil {
			return ErrNotCueBased
		}
		if err := intake.Reparse(&a.Album, m.inputDir(id), encoding); err != nil {
			return err
		}
		if m.matcher != nil && (a.Match == nil || a.Match.Status != match.StatusExact) {
			a.lookUpAgain()
			rematch = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rematch {
		m.analysis <- id
	} else {
		go m.refreshExisting(context.WithoutCancel(ctx), albumRef{job: id, index: index})
	}
	return j, nil
}
