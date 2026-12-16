package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/place"
)

const (
	LidarrOwner     = "lidarr"
	lidarrOwnerName = "Lidarr"
	lidarrMethod    = "lidarr"
)

var ErrNoHandoff = errors.New("the Lidarr hand-off folder is not set")

type LidarrOrigin struct {
	DownloadID string `json:"download_id"`
	Title      string `json:"title"`
	Artist     string `json:"artist,omitempty"`
	Album      string `json:"album,omitempty"`
	ReleaseID  string `json:"release_id,omitempty"`
	Tracks     int    `json:"tracks,omitempty"`
}

type Handoff interface {
	HandoffDir() (string, bool)
	Import(ctx context.Context, dir, downloadID string) error
}

func (m *Manager) FromLidarr(ctx context.Context, origin LidarrOrigin, dir string) (*Job, error) {
	id := newID()
	in := m.inputDir(id)
	if err := os.MkdirAll(in, 0o755); err != nil {
		return nil, err
	}
	root := filepath.Join(in, filepath.Base(dir))
	files, err := copyFolder(ctx, dir, root)
	if err != nil {
		os.RemoveAll(m.jobDir(id))
		return nil, err
	}
	o := origin
	j := &Job{ID: id, Owner: LidarrOwner, OwnerName: lidarrOwnerName, State: StateAnalysing, Files: files, Albums: []Album{}, Ignored: []string{}, Warnings: []string{}, CreatedAt: time.Now(), Lidarr: &o}
	if err := m.save(ctx, j); err != nil {
		os.RemoveAll(m.jobDir(id))
		return nil, err
	}
	m.analysis <- id
	return j, nil
}

func copyFolder(ctx context.Context, src, dst string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files = append(files, filepath.ToSlash(filepath.Join(filepath.Base(dst), rel)))
		return copyFile(p, target)
	})
	return files, err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (m *Manager) lidarrMatch(ctx context.Context, origin *LidarrOrigin, a Album) match.Result {
	if origin.ReleaseID == "" {
		return match.Result{Status: match.StatusNone, Message: "Lidarr didn't say which release it grabbed. Check the album and add it yourself."}
	}
	res, err := m.matcher.Manual(ctx, a.Album, origin.ReleaseID)
	if err != nil {
		return match.Result{Status: match.StatusNone, Message: "This rip doesn't fit the release Lidarr grabbed (" + err.Error() + "). Check it and add it yourself, or change the release in Lidarr."}
	}
	res.Method = lidarrMethod
	return res
}

func (m *Manager) autoHandOff(ctx context.Context, id string) {
	j, err := m.Get(ctx, id)
	if err != nil || j.Lidarr == nil || j.State != StateReview || len(j.Albums) != 1 {
		return
	}
	a := j.Albums[0]
	if a.State != "" || a.Match == nil || a.Match.Method != lidarrMethod || !a.UseMatch {
		return
	}
	if _, err := m.Add(ctx, id, 0, "", ""); err != nil {
		m.log.Warn("lidarr album was not queued", "job", id, "err", err)
	}
}

func (m *Manager) handOff(ctx context.Context, ref albumRef, origin *LidarrOrigin, out string) {
	dir, ok := "", false
	if m.handoff != nil {
		dir, ok = m.handoff.HandoffDir()
	}
	if !ok {
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.State, a.Error = AlbumWaiting, "The Lidarr hand-off folder is not set. The converted album is kept; set the folder and press Try again."
		})
		return
	}
	m.updateAlbum(ctx, ref, func(a *Album) { a.State, a.Error, a.Fix = AlbumPlacing, "", "" })
	name := fmt.Sprintf("%s-%d", ref.job, ref.index)
	res, err := place.Album(ctx, out, dir, name, name, "")
	if m.cancelled(ctx, ref.job) {
		return
	}
	if err != nil {
		m.log.Warn("copying into the hand-off folder failed", "job", ref.job, "err", err)
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.State, a.Error = AlbumWaiting, "Copying into the Lidarr hand-off folder failed: "+err.Error()+". The converted album is kept; press Try again."
		})
		return
	}
	os.RemoveAll(out)
	full := filepath.Join(dir, filepath.FromSlash(res.Path))
	if err := m.handoff.Import(ctx, full, origin.DownloadID); err != nil {
		if m.cancelled(ctx, ref.job) {
			return
		}
		m.log.Warn("lidarr import failed", "job", ref.job, "download", origin.DownloadID, "err", err)
		m.updateAlbum(ctx, ref, func(a *Album) {
			a.State, a.Converted, a.Progress = AlbumFailed, false, 0
			a.Error = "Lidarr didn't take the album: " + err.Error() + ". The tracks are in " + full + "."
		})
		return
	}
	j, err := m.update(ctx, ref.job, func(j *Job) error {
		a := &j.Albums[ref.index]
		a.State, a.Progress = AlbumDone, 1
		a.Notes = append(a.Notes, "Lidarr imported the album and cleared the download from its queue.")
		completeIfDone(j)
		return nil
	})
	if err == nil && j.State == StateDone {
		m.finishJob(ref.job)
	}
}
