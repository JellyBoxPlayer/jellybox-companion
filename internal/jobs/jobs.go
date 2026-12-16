package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/events"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/library"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/uploads"
)

const (
	StateAnalysing = "analysing"
	StateReview    = "needs_review"
	StateDone      = "done"
	StateFailed    = "failed"
)

var (
	ErrNotFound     = errors.New("job not found")
	ErrNoAlbum      = errors.New("album not found")
	ErrBusy         = errors.New("this album is already being added")
	ErrAdded        = errors.New("this album is already in your library")
	ErrNoLibrary    = errors.New("no music folder is set")
	ErrNotALibrary  = errors.New("this is not one of the companion's music folders")
	ErrMatching     = errors.New("the album is still being looked up on MusicBrainz")
	ErrDuplicate    = errors.New("this album is already in your music folder")
	ErrBadDuplicate = errors.New("choose replace or another")
	ErrNotEditable  = errors.New("this album is being added and can't be changed now")
	ErrNoMatcher    = errors.New("MusicBrainz lookups are turned off")
	ErrBadYear      = errors.New("the year must be four digits, like 1994")
	ErrTrackCount   = errors.New("send one entry for every track")
	ErrEmptyField   = errors.New("the album title and artist can't be empty")
	ErrNotCueBased  = errors.New("only albums with a cue sheet file have a text encoding to change")
)

type Job struct {
	ID        string        `json:"id"`
	Owner     string        `json:"owner"`
	OwnerName string        `json:"owner_name"`
	State     string        `json:"state"`
	Error     string        `json:"error,omitempty"`
	Files     []string      `json:"files"`
	Albums    []Album       `json:"albums"`
	Ignored   []string      `json:"ignored"`
	Warnings  []string      `json:"warnings"`
	Lidarr    *LidarrOrigin `json:"lidarr,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

type Libraries interface {
	Libraries() []string
	CheckPath(path string) library.Result
}

type CoverFetcher interface {
	Cover(ctx context.Context, kind, id, dst string) error
}

type Options struct {
	Store     *store.Store
	Uploads   *uploads.Store
	Prober    audio.Prober
	Broker    *events.Broker
	Libraries Libraries
	FFmpeg    string
	Matcher   *match.Matcher
	Covers    CoverFetcher
	Layout    func() layout.Layout
	Convert   func() convert.Settings
	Rescan    func(ctx context.Context, library string, rels []string) (string, error)
	Handoff   Handoff
	WorkDir   string
	Log       *slog.Logger
}

type Manager struct {
	store   *store.Store
	uploads *uploads.Store
	prober  audio.Prober
	broker  *events.Broker
	libs    Libraries
	ffmpeg  string
	matcher *match.Matcher
	covers  CoverFetcher
	layout  func() layout.Layout
	convert func() convert.Settings
	rescan  func(ctx context.Context, library string, rels []string) (string, error)
	handoff Handoff
	dir     string
	limits  intake.Limits
	log     *slog.Logger

	analysis chan string
	albums   chan albumRef
	root     context.Context

	writing sync.Mutex
	running sync.Mutex
	cancels map[string]context.CancelFunc
	ctxs    map[string]context.Context

	queue  sync.Mutex
	active int
	toScan []placedFolder
}

func NewManager(o Options) *Manager {
	m := &Manager{
		store: o.Store, uploads: o.Uploads, prober: o.Prober, broker: o.Broker, libs: o.Libraries,
		ffmpeg: o.FFmpeg, matcher: o.Matcher, covers: o.Covers, layout: o.Layout, convert: o.Convert, rescan: o.Rescan, handoff: o.Handoff,
		dir: filepath.Join(o.WorkDir, "jobs"), limits: intake.DefaultLimits, log: o.Log,
		analysis: make(chan string, 1024), albums: make(chan albumRef, 4096),
		cancels: map[string]context.CancelFunc{}, ctxs: map[string]context.Context{},
	}
	if m.layout == nil {
		m.layout = layout.Default
	}
	if m.convert == nil {
		m.convert = convert.Default
	}
	return m
}

func (m *Manager) Start(ctx context.Context, workers int) error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	m.root = ctx
	for range workers {
		go m.analyseQueued(ctx)
		go m.addQueued(ctx)
	}
	rows, err := m.store.Jobs(ctx, "")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.State == StateAnalysing {
			m.analysis <- r.ID
			continue
		}
		j, err := decode(r)
		if err != nil {
			continue
		}
		if j.State == StateReview {
			if m.needsEnrich(j) {
				m.analysis <- j.ID
			} else {
				go m.refreshJob(ctx, j)
			}
		}
		for i, a := range j.Albums {
			if a.inProgress() {
				m.enqueue(albumRef{job: j.ID, index: i})
			}
		}
	}
	go m.retryWaiting(ctx)
	return nil
}

func (m *Manager) Create(ctx context.Context, owner, ownerName string, uploadIDs []string) (*Job, error) {
	for _, id := range uploadIDs {
		if err := m.uploads.CheckOwner(id, owner); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
	}
	id := newID()
	in := m.inputDir(id)
	if err := os.MkdirAll(in, 0o755); err != nil {
		return nil, err
	}
	j := &Job{ID: id, Owner: owner, OwnerName: ownerName, State: StateAnalysing, Files: []string{}, Albums: []Album{}, Ignored: []string{}, Warnings: []string{}, CreatedAt: time.Now()}
	for _, uid := range uploadIDs {
		name, err := m.uploads.Take(uid, owner, in)
		if err != nil {
			os.RemoveAll(m.jobDir(id))
			return nil, fmt.Errorf("%s: %w", uid, err)
		}
		j.Files = append(j.Files, name)
	}
	if err := m.save(ctx, j); err != nil {
		os.RemoveAll(m.jobDir(id))
		return nil, err
	}
	m.analysis <- id
	return j, nil
}

func (m *Manager) Get(ctx context.Context, id string) (*Job, error) {
	row, err := m.store.Job(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return decode(row)
}

func (m *Manager) List(ctx context.Context, owner string) ([]*Job, error) {
	rows, err := m.store.Jobs(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]*Job, 0, len(rows))
	for _, r := range rows {
		j, err := decode(r)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, nil
}

func (m *Manager) Delete(ctx context.Context, id string) error {
	j, err := m.Get(ctx, id)
	if err != nil {
		return err
	}
	m.release(id)
	m.writing.Lock()
	err = m.store.DeleteJob(ctx, id)
	m.writing.Unlock()
	if err != nil {
		return err
	}
	os.RemoveAll(m.jobDir(id))
	m.broker.Publish(events.Event{Type: "job_deleted", Owner: j.Owner, Data: map[string]string{"id": id}})
	return nil
}

func (m *Manager) analyseQueued(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-m.analysis:
			m.analyse(ctx, id)
		}
	}
}

func (m *Manager) analyse(parent context.Context, id string) {
	ctx := m.jobCtx(id)
	j, err := m.Get(ctx, id)
	if err != nil {
		return
	}
	switch j.State {
	case StateReview:
		m.enrich(ctx, id)
		return
	case StateAnalysing:
	default:
		return
	}
	in := m.inputDir(id)
	warnings, err := intake.Unpack(ctx, in, m.limits)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		m.fail(parent, id, unpackMessage(err))
		return
	}
	res, err := intake.Analyze(ctx, in, m.prober)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		m.log.Error("analysis failed", "job", id, "err", err)
		m.fail(parent, id, "The upload could not be read: "+err.Error())
		return
	}
	albums := make([]Album, len(res.Albums))
	for i, a := range res.Albums {
		albums[i] = Album{Album: a}
	}
	if len(albums) == 0 {
		m.release(id)
	}
	_, err = m.update(parent, id, func(j *Job) error {
		j.Albums, j.Ignored = albums, res.Ignored
		j.Warnings = append(append([]string{}, warnings...), res.Warnings...)
		j.State = StateReview
		if len(albums) == 0 {
			j.State, j.Error = StateFailed, "No music was found in what you uploaded."
		}
		return nil
	})
	if err != nil {
		m.log.Error("saving job", "job", id, "err", err)
		return
	}
	if len(albums) > 0 {
		m.enrich(ctx, id)
	}
}

func unpackMessage(err error) string {
	if errors.Is(err, intake.ErrTooBig) {
		return "The archive unpacks to more than the companion allows."
	}
	return "The upload could not be unpacked: " + err.Error()
}

func (m *Manager) fail(ctx context.Context, id, msg string) {
	m.release(id)
	_, err := m.update(ctx, id, func(j *Job) error {
		j.State, j.Error = StateFailed, msg
		return nil
	})
	if err != nil {
		m.log.Error("saving job", "job", id, "err", err)
	}
}

func (m *Manager) update(ctx context.Context, id string, fn func(j *Job) error) (*Job, error) {
	ctx = context.WithoutCancel(ctx)
	m.writing.Lock()
	defer m.writing.Unlock()
	j, err := m.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := fn(j); err != nil {
		return nil, err
	}
	return j, m.save(ctx, j)
}

func (m *Manager) save(ctx context.Context, j *Job) error {
	j.UpdatedAt = time.Now()
	for i := range j.Albums {
		p := j.Albums[i].Effective().Preview
		j.Albums[i].Shown = &p
	}
	raw, err := json.Marshal(j)
	if err != nil {
		return err
	}
	if err := m.store.PutJob(ctx, store.JobRow{ID: j.ID, Owner: j.Owner, State: j.State, Data: raw, CreatedAt: j.CreatedAt}); err != nil {
		return err
	}
	m.broker.Publish(events.Event{Type: "job", Owner: j.Owner, Data: j})
	return nil
}

func decode(r store.JobRow) (*Job, error) {
	var j Job
	if err := json.Unmarshal(r.Data, &j); err != nil {
		return nil, err
	}
	return &j, nil
}

func (m *Manager) jobCtx(id string) context.Context {
	m.running.Lock()
	defer m.running.Unlock()
	if ctx, ok := m.ctxs[id]; ok {
		return ctx
	}
	ctx, cancel := context.WithCancel(m.root)
	m.ctxs[id], m.cancels[id] = ctx, cancel
	return ctx
}

func (m *Manager) release(id string) {
	m.running.Lock()
	defer m.running.Unlock()
	if cancel, ok := m.cancels[id]; ok {
		cancel()
		delete(m.cancels, id)
		delete(m.ctxs, id)
	}
}

func (m *Manager) jobDir(id string) string   { return filepath.Join(m.dir, id) }
func (m *Manager) inputDir(id string) string { return filepath.Join(m.dir, id, "in") }

func newID() string {
	b := make([]byte, 10)
	rand.Read(b)
	return hex.EncodeToString(b)
}
