package jobs

import (
	"context"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
)

const (
	AlbumQueued     = "queued"
	AlbumProcessing = "processing"
	AlbumPlacing    = "placing"
	AlbumWaiting    = "waiting_library"
	AlbumDone       = "done"
	AlbumSkipped    = "skipped"
	AlbumFailed     = "failed"
)

const (
	DuplicateReplace = "replace"
	DuplicateAnother = "another"
)

type Album struct {
	intake.Album
	State     string   `json:"state,omitempty"`
	Progress  float64  `json:"progress,omitempty"`
	Error     string   `json:"error,omitempty"`
	Fix       string   `json:"fix,omitempty"`
	Library   string   `json:"library,omitempty"`
	Converted bool     `json:"converted,omitempty"`
	Placed    string   `json:"placed,omitempty"`
	Rescan    string   `json:"rescan,omitempty"`
	RescanErr bool     `json:"rescan_error,omitempty"`
	Notes     []string `json:"notes,omitempty"`

	Matching   bool          `json:"matching,omitempty"`
	Match      *match.Result `json:"match,omitempty"`
	UseMatch   bool          `json:"use_match,omitempty"`
	LocalCover string        `json:"local_cover,omitempty"`
	MatchCover string        `json:"match_cover,omitempty"`
	CoverRev   int           `json:"cover_rev,omitempty"`

	Edits           *Edits `json:"edits,omitempty"`
	Single          *bool  `json:"single,omitempty"`
	Existing        string `json:"existing,omitempty"`
	ExistingLibrary string `json:"existing_library,omitempty"`
	OnDuplicate     string `json:"on_duplicate,omitempty"`
	Replaced        string `json:"replaced,omitempty"`

	Shown      *intake.Preview `json:"shown,omitempty"`
	Folder     string          `json:"folder,omitempty"`
	MergedInto string          `json:"merged_into,omitempty"`
}

type albumRef struct {
	job   string
	index int
}

func (a Album) CoverFile() string {
	if a.UseMatch && a.MatchCover != "" {
		return a.MatchCover
	}
	return a.LocalCover
}

func (a Album) inProgress() bool {
	switch a.State {
	case AlbumQueued, AlbumProcessing, AlbumPlacing:
		return true
	}
	return false
}

func (a *Album) lookUpAgain() {
	a.Match, a.Matching, a.UseMatch = nil, true, false
}

func (m *Manager) updateAlbum(ctx context.Context, ref albumRef, fn func(a *Album)) {
	m.update(ctx, ref.job, func(j *Job) error {
		if ref.index >= len(j.Albums) {
			return ErrNoAlbum
		}
		fn(&j.Albums[ref.index])
		return nil
	})
}

func (m *Manager) editAlbum(ctx context.Context, id string, index int, fn func(a *Album) error) (*Job, error) {
	return m.update(ctx, id, func(j *Job) error { return editIn(j, index, fn) })
}

func (m *Manager) editAndRecheck(ctx context.Context, id string, index int, fn func(a *Album) error) (*Job, error) {
	j, err := m.editAlbum(ctx, id, index, fn)
	if err == nil {
		go m.refreshExisting(context.WithoutCancel(ctx), albumRef{job: id, index: index})
	}
	return j, err
}

func editIn(j *Job, index int, fn func(a *Album) error) error {
	if index < 0 || index >= len(j.Albums) {
		return ErrNoAlbum
	}
	a := &j.Albums[index]
	switch a.State {
	case "", AlbumFailed, AlbumWaiting, AlbumSkipped:
	case AlbumDone:
		return ErrAdded
	default:
		return ErrNotEditable
	}
	if err := fn(a); err != nil {
		return err
	}
	a.Converted = false
	if a.State == AlbumWaiting {
		a.State = AlbumFailed
	}
	return nil
}

func completeIfDone(j *Job) {
	for _, a := range j.Albums {
		if a.State != AlbumDone && a.State != AlbumSkipped {
			return
		}
	}
	j.State = StateDone
}
