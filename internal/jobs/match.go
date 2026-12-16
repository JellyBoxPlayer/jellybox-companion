package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/musicbrainz"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/process"
)

func (m *Manager) needsEnrich(j *Job) bool {
	for _, a := range j.Albums {
		if a.State == "" && (a.Matching || a.CoverRev == 0 || (m.matcher != nil && a.Match == nil)) {
			return true
		}
	}
	return false
}

func (m *Manager) enrich(ctx context.Context, id string) {
	j, err := m.Get(ctx, id)
	if err != nil {
		return
	}
	for i, a := range j.Albums {
		if ctx.Err() != nil {
			return
		}
		if a.State != "" {
			continue
		}
		ref := albumRef{job: id, index: i}
		if a.CoverRev == 0 {
			rel := m.localCover(ctx, id, i, a)
			m.updateAlbum(ctx, ref, func(a *Album) { a.LocalCover, a.CoverRev = rel, a.CoverRev+1 })
		}
		if m.matcher == nil || (a.Match != nil && !a.Matching) {
			continue
		}
		m.updateAlbum(ctx, ref, func(a *Album) { a.Matching = true })
		var res match.Result
		if j.Lidarr != nil {
			res = m.lidarrMatch(ctx, j.Lidarr, a)
		} else {
			res = m.matcher.Match(ctx, a.Album)
		}
		if ctx.Err() != nil {
			return
		}
		cover := m.matchCover(ctx, id, i, res)
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.Matching, a.Match, a.MatchCover = false, &res, cover
			a.UseMatch = res.Status == match.StatusExact || res.Status == match.StatusCheck
			a.CoverRev++
		})
	}
	m.refreshJob(ctx, j)
	if j.Lidarr != nil {
		m.autoHandOff(ctx, id)
	}
}

func (m *Manager) UseMatch(ctx context.Context, id string, index int, use bool) (*Job, error) {
	return m.editAndRecheck(ctx, id, index, func(a *Album) error {
		if use && (a.Match == nil || a.Match.Preview == nil) {
			return ErrNoAlbum
		}
		a.UseMatch = use
		a.CoverRev++
		return nil
	})
}

func (m *Manager) Rematch(ctx context.Context, id string, index int) (*Job, error) {
	if m.matcher == nil {
		return nil, ErrNoMatcher
	}
	j, err := m.editAlbum(ctx, id, index, func(a *Album) error {
		if a.Matching {
			return ErrNotEditable
		}
		a.lookUpAgain()
		return nil
	})
	if err == nil {
		m.analysis <- id
	}
	return j, err
}

func (m *Manager) MatchRelease(ctx context.Context, id string, index int, input string) (*Job, error) {
	if m.matcher == nil {
		return nil, ErrNoMatcher
	}
	j, err := m.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(j.Albums) {
		return nil, ErrNoAlbum
	}
	res, err := m.matcher.Manual(ctx, j.Albums[index].Album, input)
	if err != nil {
		return nil, err
	}
	cover := m.matchCover(ctx, id, index, res)
	return m.editAndRecheck(ctx, id, index, func(a *Album) error {
		a.Match, a.Matching, a.UseMatch, a.MatchCover = &res, false, true, cover
		a.CoverRev++
		return nil
	})
}

func (m *Manager) CoverPath(j *Job, index int) string {
	if index < 0 || index >= len(j.Albums) {
		return ""
	}
	rel := j.Albums[index].CoverFile()
	if rel == "" {
		return ""
	}
	return filepath.Join(m.jobDir(j.ID), rel)
}

func (m *Manager) coversDir(id string) (string, bool) {
	dir := filepath.Join(m.jobDir(id), "covers")
	return dir, os.MkdirAll(dir, 0o755) == nil
}

func (m *Manager) localCover(ctx context.Context, id string, i int, a Album) string {
	dir, ok := m.coversDir(id)
	if !ok {
		return ""
	}
	p, err := process.LocalCover(ctx, m.ffmpeg, a.Album, m.inputDir(id), filepath.Join(dir, fmt.Sprintf("%d-local", i)))
	if err != nil || p == "" {
		return ""
	}
	rel, _ := filepath.Rel(m.jobDir(id), p)
	return rel
}

func (m *Manager) matchCover(ctx context.Context, id string, i int, res match.Result) string {
	if m.covers == nil || res.Release == nil {
		return ""
	}
	dir, ok := m.coversDir(id)
	if !ok {
		return ""
	}
	name := fmt.Sprintf("%d-mb-%s.jpg", i, res.Release.ID)
	rel, dst := filepath.Join("covers", name), filepath.Join(dir, name)
	if _, err := os.Stat(dst); err == nil {
		return rel
	}
	tries := [][2]string{{"release", res.Release.ID}}
	if res.Release.GroupID != "" {
		tries = append(tries, [2]string{"release-group", res.Release.GroupID})
	}
	for _, t := range tries {
		err := m.covers.Cover(ctx, t[0], t[1], dst)
		if err == nil {
			return rel
		}
		if !errors.Is(err, musicbrainz.ErrNoCover) {
			m.log.Info("cover art download failed", "release", res.Release.ID, "err", err)
		}
	}
	return ""
}
