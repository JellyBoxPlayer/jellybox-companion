package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/library"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/place"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/process"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

func (m *Manager) Add(ctx context.Context, id string, index int, lib, duplicate string) (*Job, error) {
	if duplicate != "" && duplicate != DuplicateReplace && duplicate != DuplicateAnother {
		return nil, ErrBadDuplicate
	}
	libs := m.libs.Libraries()
	if len(libs) == 0 {
		return nil, ErrNoLibrary
	}
	if lib == "" {
		lib = libs[0]
	}
	if !slices.Contains(libs, lib) {
		return nil, ErrNotALibrary
	}
	j, err := m.update(ctx, id, func(j *Job) error {
		if index < 0 || index >= len(j.Albums) {
			return ErrNoAlbum
		}
		a := &j.Albums[index]
		switch {
		case j.State == StateDone || a.State == AlbumDone:
			return ErrAdded
		case a.inProgress():
			return ErrBusy
		case a.Matching:
			return ErrMatching
		case a.Existing != "" && a.ExistingLibrary == lib && duplicate == "":
			return ErrDuplicate
		}
		if a.Library != lib {
			a.Converted = false
		}
		a.State, a.Library, a.OnDuplicate, a.Error, a.Fix, a.Progress = AlbumQueued, lib, duplicate, "", "", 0
		return nil
	})
	if err != nil {
		return nil, err
	}
	m.albums <- albumRef{job: id, index: index}
	return j, nil
}

func (m *Manager) addQueued(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ref := <-m.albums:
			m.addAlbum(ref)
		}
	}
}

func (m *Manager) outDir(ref albumRef) string {
	return filepath.Join(m.dir, ref.job, "out", strconv.Itoa(ref.index))
}

func (m *Manager) addAlbum(ref albumRef) {
	ctx := m.jobCtx(ref.job)
	var album Album
	_, err := m.update(ctx, ref.job, func(j *Job) error {
		if ref.index >= len(j.Albums) || j.Albums[ref.index].State == AlbumDone {
			return ErrNoAlbum
		}
		a := &j.Albums[ref.index]
		if !a.Converted {
			a.State, a.Progress = AlbumProcessing, 0
		}
		album = *a
		return nil
	})
	if err != nil {
		return
	}
	out := m.outDir(ref)
	if !album.Converted && !m.convertAlbum(ctx, ref, album, out) {
		return
	}
	m.placeAlbum(ctx, ref, album, out)
}

func (m *Manager) convertAlbum(ctx context.Context, ref albumRef, album Album, out string) bool {
	cover := ""
	if rel := album.CoverFile(); rel != "" {
		cover = filepath.Join(m.jobDir(ref.job), rel)
	}
	var reported time.Time
	res, err := process.Album(ctx, album.Effective(), process.Options{
		FFmpeg: m.ffmpeg, InputDir: m.inputDir(ref.job), OutDir: out, Cover: cover, Layout: m.layout(), Convert: m.convert(),
		Progress: func(p float64) {
			if time.Since(reported) < 700*time.Millisecond && p < 1 {
				return
			}
			reported = time.Now()
			m.updateAlbum(ctx, ref, func(a *Album) { a.Progress = p })
		},
	})
	if m.cancelled(ctx, ref.job) {
		return false
	}
	if err != nil {
		m.log.Warn("converting failed", "job", ref.job, "album", ref.index, "err", err)
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.State, a.Error, a.Progress = AlbumFailed, "Converting failed: "+err.Error()+".", 0
		})
		return false
	}
	m.updateAlbum(ctx, ref, func(a *Album) {
		a.Converted, a.Progress, a.Notes = true, 1, res.Warnings
	})
	return true
}

func (m *Manager) placeAlbum(ctx context.Context, ref albumRef, album Album, out string) {
	eff, lib := album.Effective(), album.Library
	if check := m.libs.CheckPath(lib); !check.OK {
		msg, fix := "The music folder can't be used right now.", ""
		for _, p := range check.Problems {
			if p.Level == library.Error {
				msg, fix = p.Message, p.Fix
				break
			}
		}
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.State, a.Error, a.Fix = AlbumWaiting, msg+" The converted album is kept and will be copied when the folder works again.", fix
		})
		return
	}
	m.updateAlbum(ctx, ref, func(a *Album) { a.State, a.Error, a.Fix = AlbumPlacing, "", "" })
	replace := ""
	if album.OnDuplicate == DuplicateReplace {
		if found := m.findExisting(ctx, eff, []string{lib}); found.rel != "" {
			replace = filepath.Join(lib, filepath.FromSlash(found.rel))
		}
	}
	res, err := place.Album(ctx, out, lib, m.target(ctx, eff, lib).Path, fmt.Sprintf("%s-%d", ref.job, ref.index), replace)
	if m.cancelled(ctx, ref.job) {
		return
	}
	if err != nil {
		m.log.Warn("copying into the library failed", "job", ref.job, "album", ref.index, "err", err)
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.State, a.Error = AlbumWaiting, "Copying into the music folder failed: "+err.Error()+". The converted album is kept; press Try again."
		})
		return
	}
	os.RemoveAll(out)
	rescan, rescanErr := m.askForRescan(ctx, lib, res.Path)
	j, err := m.update(ctx, ref.job, func(j *Job) error {
		a := &j.Albums[ref.index]
		a.State, a.Placed, a.Progress, a.Existing, a.ExistingLibrary = AlbumDone, res.Path, 1, "", ""
		a.Rescan, a.RescanErr = rescan, rescanErr
		if replace != "" {
			a.Replaced, _ = filepath.Rel(lib, replace)
		}
		if res.Renamed {
			a.Notes = append(a.Notes, "A folder with this name was already there, so the album was put in "+res.Path+".")
		}
		completeIfDone(j)
		return nil
	})
	if err == nil && j.State == StateDone {
		m.finishJob(ref.job)
	}
}

func (m *Manager) askForRescan(ctx context.Context, lib, rel string) (string, bool) {
	if m.rescan == nil {
		return "", false
	}
	name, err := m.rescan(ctx, lib, rel)
	switch {
	case name == "":
		return "", false
	case err != nil:
		m.log.Warn("the media server didn't start a scan", "server", name, "err", err)
		return name + " didn't start a scan (" + err.Error() + "). The album shows up after its next scan.", true
	}
	return "Asked " + name + " to scan the new folder.", false
}

func (m *Manager) Skip(ctx context.Context, id string, index int) (*Job, error) {
	j, err := m.update(ctx, id, func(j *Job) error {
		err := editIn(j, index, func(a *Album) error {
			a.State = AlbumSkipped
			return nil
		})
		if err == nil {
			completeIfDone(j)
		}
		return err
	})
	if err == nil && j.State == StateDone {
		m.finishJob(id)
	}
	return j, err
}

func (m *Manager) cancelled(ctx context.Context, id string) bool {
	if ctx.Err() == nil {
		return false
	}
	if _, err := m.store.Job(context.Background(), id); errors.Is(err, store.ErrNotFound) {
		os.RemoveAll(m.jobDir(id))
	}
	return true
}

func (m *Manager) finishJob(id string) {
	os.RemoveAll(m.inputDir(id))
	os.RemoveAll(filepath.Join(m.jobDir(id), "out"))
	m.release(id)
}

func (m *Manager) retryWaiting(ctx context.Context) {
	t := time.NewTicker(2 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		rows, err := m.store.Jobs(ctx, "")
		if err != nil {
			continue
		}
		for _, r := range rows {
			j, err := decode(r)
			if err != nil {
				continue
			}
			for i, a := range j.Albums {
				if a.State == AlbumWaiting && a.Converted && m.libs.CheckPath(a.Library).OK {
					m.Add(ctx, j.ID, i, a.Library, a.OnDuplicate)
				}
			}
		}
	}
}
