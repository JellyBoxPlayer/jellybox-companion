package jobs

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
)

const maxFoldersToProbe = 60

type existing struct {
	library string
	rel     string
}

func (m *Manager) target(ctx context.Context, a intake.Album, lib string) layout.Resolved {
	l := m.layout()
	q := layout.QualityOf(a, m.convert())
	rel := layout.AlbumPath(l, a.Preview, q)
	return layout.Resolve(ctx, lib, rel, layout.ArtistComponent(l, a.Preview, q, rel), a.Preview.MBAlbumArtistID, m.prober)
}

func (m *Manager) findExisting(ctx context.Context, a intake.Album, libs []string) existing {
	for _, lib := range libs {
		t := m.target(ctx, a, lib)
		full := filepath.Join(lib, filepath.FromSlash(t.Path))
		if st, err := os.Stat(full); err == nil && st.IsDir() {
			return existing{library: lib, rel: t.Path}
		}
		id := a.Preview.MBAlbumID
		if id == "" || m.prober == nil {
			continue
		}
		parent := path.Dir(t.Path)
		dir := filepath.Join(lib, filepath.FromSlash(parent))
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		probed := 0
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || probed >= maxFoldersToProbe {
				continue
			}
			probed++
			file := layout.FirstAudio(filepath.Join(dir, e.Name()), 2)
			if file == "" {
				continue
			}
			info, err := m.prober.Probe(ctx, file)
			if err == nil && strings.EqualFold(info.Tag("musicbrainz_albumid", "musicbrainz album id"), id) {
				return existing{library: lib, rel: path.Join(parent, e.Name())}
			}
		}
	}
	return existing{}
}

func (m *Manager) refreshExisting(ctx context.Context, ref albumRef) {
	j, err := m.Get(ctx, ref.job)
	if err != nil || ref.index >= len(j.Albums) {
		return
	}
	a := j.Albums[ref.index]
	if j.Lidarr != nil || a.State == AlbumDone || a.Matching {
		return
	}
	libs := m.libs.Libraries()
	if a.Library != "" {
		libs = []string{a.Library}
	}
	if len(libs) == 0 {
		return
	}
	eff := a.Effective()
	t := m.target(ctx, eff, libs[0])
	found := m.findExisting(ctx, eff, libs)
	m.updateAlbum(ctx, ref, func(a *Album) {
		if a.State != AlbumDone {
			a.Existing, a.ExistingLibrary = found.rel, found.library
			a.Folder, a.MergedInto = t.Path, t.Merged
		}
	})
}

func (m *Manager) refreshJob(ctx context.Context, j *Job) {
	for i := range j.Albums {
		m.refreshExisting(ctx, albumRef{job: j.ID, index: i})
	}
}

func (m *Manager) RefreshAll(ctx context.Context) {
	rows, err := m.store.Jobs(ctx, "")
	if err != nil {
		return
	}
	for _, r := range rows {
		if j, err := decode(r); err == nil && j.State == StateReview {
			m.refreshJob(ctx, j)
		}
	}
}
