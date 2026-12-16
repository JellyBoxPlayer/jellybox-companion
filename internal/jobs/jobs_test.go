package jobs

import (
	"go.uploadedlobster.com/mbtypes"
	mb "go.uploadedlobster.com/musicbrainzws2"

	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/events"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/library"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/musicbrainz"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/uploads"
)

type testLibs []string

func (l testLibs) Libraries() []string { return l }

func (testLibs) CheckPath(p string) library.Result { return library.Check(p, library.Env{}) }

type fakeProber map[string]audio.Info

func (f fakeProber) Probe(_ context.Context, p string) (audio.Info, error) {
	if info, ok := f[filepath.Base(p)]; ok {
		return info, nil
	}
	return audio.Info{}, audio.ErrNoAudio
}

func putUpload(t *testing.T, dir, id, owner, name, body string, complete bool) {
	t.Helper()
	size := len(body)
	if !complete {
		size++
	}
	info, _ := json.Marshal(map[string]any{
		"ID": id, "Size": size, "Offset": 0,
		"MetaData": map[string]string{"filename": filepath.Base(name), "relativePath": name, "jbx_owner": owner},
	})
	os.WriteFile(filepath.Join(dir, id+".info"), info, 0o644)
	os.WriteFile(filepath.Join(dir, id), []byte(body), 0o644)
}

func setup(t *testing.T, prober audio.Prober, libs ...string) (*Manager, *uploads.Store, *events.Broker) {
	t.Helper()
	return setupWith(t, prober, nil, libs...)
}

func setupWith(t *testing.T, prober audio.Prober, change func(*Options), libs ...string) (*Manager, *uploads.Store, *events.Broker) {
	t.Helper()
	work := t.TempDir()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	up, err := uploads.New(filepath.Join(work, "uploads"), 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	broker := events.NewBroker()
	o := Options{Store: st, Uploads: up, Prober: prober, Broker: broker, Libraries: testLibs(libs), WorkDir: work, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if change != nil {
		change(&o)
	}
	m := NewManager(o)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := m.Start(ctx, 1); err != nil {
		t.Fatal(err)
	}
	return m, up, broker
}

func waitState(t *testing.T, ch <-chan events.Event, id, state string) *Job {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e := <-ch:
			if j, ok := e.Data.(*Job); ok && j.ID == id && j.State == state {
				return j
			}
		case <-timeout:
			t.Fatalf("job %s never reached %s", id, state)
		}
	}
}

func needFFmpeg(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " not installed")
		}
	}
}

func TestUploadsBecomeAlbums(t *testing.T) {
	m, up, broker := setup(t, fakeProber{
		"01.flac": {Codec: "flac", Lossless: true, Duration: 100, SampleRate: 44100, Channels: 2, Tags: map[string]string{"album": "A"}},
		"02.flac": {Codec: "flac", Lossless: true, Duration: 100, SampleRate: 44100, Channels: 2, Tags: map[string]string{"album": "A"}},
	})
	putUpload(t, up.Dir, "u1", "alice", "Album/01.flac", "a", true)
	putUpload(t, up.Dir, "u2", "alice", "Album/02.flac", "b", true)
	ch, stop := broker.Subscribe()
	defer stop()

	j, err := m.Create(context.Background(), "alice", "Alice", []string{"u1", "u2"})
	if err != nil {
		t.Fatal(err)
	}
	done := waitState(t, ch, j.ID, StateReview)
	if len(done.Albums) != 1 || len(done.Albums[0].Sources) != 2 || done.Albums[0].Preview.Title != "A" {
		t.Fatalf("job = %+v", done)
	}
	if _, err := os.Stat(filepath.Join(up.Dir, "u1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("upload should be moved into the job")
	}
	list, _ := m.List(context.Background(), "alice")
	if len(list) != 1 {
		t.Fatalf("list = %v", list)
	}
	if err := m.Delete(context.Background(), j.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get(context.Background(), j.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get after delete err = %v", err)
	}
}

func TestNoMusicFails(t *testing.T) {
	m, up, broker := setup(t, fakeProber{})
	putUpload(t, up.Dir, "u1", "alice", "readme.txt", "hello", true)
	ch, stop := broker.Subscribe()
	defer stop()
	j, err := m.Create(context.Background(), "alice", "Alice", []string{"u1"})
	if err != nil {
		t.Fatal(err)
	}
	failed := waitState(t, ch, j.ID, StateFailed)
	if failed.Error == "" || len(failed.Ignored) != 1 {
		t.Fatalf("job = %+v", failed)
	}
}

func TestUploadChecks(t *testing.T) {
	m, up, _ := setup(t, fakeProber{})
	putUpload(t, up.Dir, "mine", "alice", "a.flac", "abc", false)
	putUpload(t, up.Dir, "theirs", "bob", "b.flac", "abc", true)
	ctx := context.Background()
	if _, err := m.Create(ctx, "alice", "Alice", []string{"theirs"}); !errors.Is(err, uploads.ErrNotYours) {
		t.Fatalf("other's upload err = %v", err)
	}
	if _, err := m.Create(ctx, "alice", "Alice", []string{"mine"}); !errors.Is(err, uploads.ErrIncomplete) {
		t.Fatalf("incomplete err = %v", err)
	}
	if _, err := m.Create(ctx, "alice", "Alice", []string{"../etc"}); !errors.Is(err, uploads.ErrNotFound) {
		t.Fatalf("bad id err = %v", err)
	}
}

func TestAddAlbumConvertsAndCopiesIntoLibrary(t *testing.T) {
	needFFmpeg(t)
	lib := t.TempDir()
	m, up, broker := setup(t, audio.FFprobe{}, lib)
	src := t.TempDir()
	wav := filepath.Join(src, "image.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anoisesrc=d=4:r=44100", "-ac", "2", "-c:a", "pcm_s16le", wav).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	raw, _ := os.ReadFile(wav)
	putUpload(t, up.Dir, "u1", "alice", "Rip/image.wav", string(raw), true)
	putUpload(t, up.Dir, "u2", "alice", "Rip/image.cue", "PERFORMER \"Band\"\nTITLE \"Record\"\nREM DATE 2004\nFILE \"image.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"First\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"Second\"\n    INDEX 01 00:02:00\n", true)
	ch, stop := broker.Subscribe()
	defer stop()

	j, err := m.Create(context.Background(), "alice", "Alice", []string{"u1", "u2"})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, ch, j.ID, StateReview)
	if _, err := m.Add(context.Background(), j.ID, 0, "/somewhere/else", ""); !errors.Is(err, ErrNotALibrary) {
		t.Fatalf("other folder err = %v", err)
	}
	if _, err := m.Add(context.Background(), j.ID, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, ch, j.ID, StateDone)
	a := done.Albums[0]
	if a.State != AlbumDone || a.Placed != "Band/Record (2004)" {
		t.Fatalf("album = %+v", a)
	}
	for _, f := range []string{"01 - First.flac", "02 - Second.flac"} {
		if _, err := os.Stat(filepath.Join(lib, "Band", "Record (2004)", f)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Add(context.Background(), j.ID, 0, "", ""); !errors.Is(err, ErrAdded) {
		t.Fatalf("second add err = %v", err)
	}
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(m.inputDir(j.ID)); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("work files should be removed once every album is added")
		}
	}
}

type fakeMB struct{ release mb.Release }

func (f fakeMB) Release(_ context.Context, id string) (mb.Release, error) {
	if id == string(f.release.ID) {
		return f.release, nil
	}
	return mb.Release{}, &mb.ClientError{StatusCode: 404}
}

func (f fakeMB) DiscID(context.Context, string, string) (mb.DiscID, error) {
	return mb.DiscID{}, &mb.ClientError{StatusCode: 404}
}

func (f fakeMB) SearchReleases(context.Context, string, int) ([]mb.Release, error) {
	return []mb.Release{f.release}, nil
}

type fakeCovers struct{ jpeg []byte }

func (f fakeCovers) Cover(_ context.Context, kind, _ string, dst string) error {
	if kind != "release" {
		return musicbrainz.ErrNoCover
	}
	return os.WriteFile(dst, f.jpeg, 0o644)
}

func TestMusicBrainzMatchIsUsedForTagsFolderAndCover(t *testing.T) {
	needFFmpeg(t)
	src := t.TempDir()
	jpg := filepath.Join(src, "c.jpg")
	exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=32x32", "-frames:v", "1", jpg).Run()
	jpeg, _ := os.ReadFile(jpg)
	sec := func(s int) mbtypes.Duration { return mbtypes.Duration{Duration: time.Duration(s) * time.Second} }
	rel := mb.Release{
		ID: "11111111-2222-3333-4444-555555555555", Title: "Real Record", Score: 100,
		ArtistCredit: mb.ArtistCredit{{Name: "Real Band", Artist: mb.Artist{ID: "a1"}}},
		Date:         mbtypes.PartialDate{Year: 1994},
		Media: mb.MediaList{{Position: 1, Format: "CD", Tracks: []mb.Track{
			{ID: "t1", Title: "Real First", Position: 1, Length: sec(2), Recording: mb.Recording{ID: "r1"}},
			{ID: "t2", Title: "Real Second", Position: 2, Length: sec(2), Recording: mb.Recording{ID: "r2"}},
		}}},
	}
	lib := t.TempDir()
	m, up, broker := setupWith(t, audio.FFprobe{}, func(o *Options) {
		o.Matcher = &match.Matcher{Source: fakeMB{release: rel}}
		o.Covers = fakeCovers{jpeg: jpeg}
	}, lib)
	wav := filepath.Join(src, "image.wav")
	exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anoisesrc=d=4:r=48000", "-ac", "2", "-c:a", "pcm_s16le", wav).Run()
	raw, _ := os.ReadFile(wav)
	putUpload(t, up.Dir, "u1", "alice", "Rip/image.wav", string(raw), true)
	putUpload(t, up.Dir, "u2", "alice", "Rip/image.cue", "PERFORMER \"Band\"\nTITLE \"Record\"\nFILE \"image.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 00:02:00\n", true)
	ch, stop := broker.Subscribe()
	defer stop()
	j, err := m.Create(context.Background(), "alice", "Alice", []string{"u1", "u2"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, _ := m.Get(context.Background(), j.ID)
		if got != nil && len(got.Albums) == 1 && got.Albums[0].Match != nil {
			a := got.Albums[0]
			if a.Match.Status != match.StatusCheck || !a.UseMatch || a.MatchCover == "" {
				t.Fatalf("album = %+v match = %+v", a, a.Match)
			}
			if p := m.CoverPath(got, 0); p == "" {
				t.Fatal("no cover path")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never matched")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := m.Add(context.Background(), j.ID, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, ch, j.ID, StateDone)
	dir := filepath.Join(lib, "Real Band", "Real Record (1994)")
	if done.Albums[0].Placed != "Real Band/Real Record (1994)" {
		t.Fatalf("placed = %s", done.Albums[0].Placed)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "cover.jpg"))
	if string(got) != string(jpeg) {
		t.Fatal("cover.jpg is not the Cover Art Archive image")
	}
	info, err := audio.FFprobe{}.Probe(context.Background(), filepath.Join(dir, "02 - Real Second.flac"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Tag("musicbrainz_albumid") != string(rel.ID) || info.Tag("musicbrainz_trackid") != "r2" || info.Tag("musicbrainz_releasetrackid") != "t2" {
		t.Fatalf("tags = %v", info.Tags)
	}
	if p := m.CoverPath(done, 0); p == "" {
		t.Fatal("cover should survive cleanup")
	}
}

func reviewJob(t *testing.T, m *Manager, up *uploads.Store, ch <-chan events.Event, name, cueText string) *Job {
	t.Helper()
	src := t.TempDir()
	wav := filepath.Join(src, "image.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anoisesrc=d=4:r=44100", "-ac", "2", "-c:a", "pcm_s16le", wav).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	raw, _ := os.ReadFile(wav)
	putUpload(t, up.Dir, name+"-wav", "alice", "Rip/image.wav", string(raw), true)
	putUpload(t, up.Dir, name+"-cue", "alice", "Rip/image.cue", cueText, true)
	j, err := m.Create(context.Background(), "alice", "Alice", []string{name + "-wav", name + "-cue"})
	if err != nil {
		t.Fatal(err)
	}
	return waitState(t, ch, j.ID, StateReview)
}

const simpleCue = "PERFORMER \"Band\"\nTITLE \"Record\"\nREM DATE 2004\nFILE \"image.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"First\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"Second\"\n    INDEX 01 00:02:00\n"

func waitAlbum(t *testing.T, m *Manager, id string, ok func(a Album) bool) Album {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if j, err := m.Get(context.Background(), id); err == nil && len(j.Albums) > 0 && ok(j.Albums[0]) {
			return j.Albums[0]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("album never reached the expected state")
	return Album{}
}

func TestEditsAndAlreadyInLibrary(t *testing.T) {
	needFFmpeg(t)
	lib := t.TempDir()
	m, up, broker := setup(t, audio.FFprobe{}, lib)
	ch, stop := broker.Subscribe()
	defer stop()
	ctx := context.Background()

	old := filepath.Join(lib, "Band", "Record (2004)")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "old.txt"), []byte("old"), 0o644)

	j := reviewJob(t, m, up, ch, "a", simpleCue)
	waitAlbum(t, m, j.ID, func(a Album) bool { return a.Existing == "Band/Record (2004)" })
	if _, err := m.Add(ctx, j.ID, 0, "", ""); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("add over an existing album err = %v", err)
	}

	f := AlbumFields{Title: "Record", Artist: "Band", Year: "2004", Tracks: []TrackFields{{Title: "First", Artist: "Band"}, {Title: "Second", Artist: "Band"}}}
	f.Title = "Other Record"
	if _, err := m.Edit(ctx, j.ID, 0, AlbumFields{Title: "x", Artist: "y", Year: "94", Tracks: f.Tracks}); !errors.Is(err, ErrBadYear) {
		t.Fatalf("bad year err = %v", err)
	}
	if _, err := m.Edit(ctx, j.ID, 0, AlbumFields{Title: "x", Artist: "y", Tracks: f.Tracks[:1]}); !errors.Is(err, ErrTrackCount) {
		t.Fatalf("track count err = %v", err)
	}
	f.Tracks[1].Title = "Second (Live)"
	if _, err := m.Edit(ctx, j.ID, 0, f); err != nil {
		t.Fatal(err)
	}
	a := waitAlbum(t, m, j.ID, func(a Album) bool { return a.Existing == "" })
	if a.Edits == nil || a.Edits.Artist != nil || *a.Edits.Title != "Other Record" || len(a.Edits.Tracks) != 1 {
		t.Fatalf("edits = %+v", a.Edits)
	}
	if _, err := m.ResetEdits(ctx, j.ID, 0); err != nil {
		t.Fatal(err)
	}
	waitAlbum(t, m, j.ID, func(a Album) bool { return a.Edits == nil && a.Existing != "" })

	if _, err := m.Add(ctx, j.ID, 0, "", DuplicateReplace); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, ch, j.ID, StateDone)
	if done.Albums[0].Placed != "Band/Record (2004)" || done.Albums[0].Replaced != "Band/Record (2004)" {
		t.Fatalf("album = %+v", done.Albums[0])
	}
	if _, err := os.Stat(filepath.Join(old, "old.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("old copy should be gone")
	}
	if _, err := os.Stat(filepath.Join(old, "02 - Second.flac")); err != nil {
		t.Fatal(err)
	}

	j2 := reviewJob(t, m, up, ch, "b", simpleCue)
	waitAlbum(t, m, j2.ID, func(a Album) bool { return a.Existing != "" })
	if _, err := m.Skip(ctx, j2.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Get(ctx, j2.ID); got.State != StateDone || got.Albums[0].State != AlbumSkipped {
		t.Fatalf("after skip = %+v", got)
	}
}

func TestLayoutAndExistingArtistFolder(t *testing.T) {
	needFFmpeg(t)
	lib := t.TempDir()
	os.MkdirAll(filepath.Join(lib, "BAND", "Older Record"), 0o755)
	l := layout.Layout{Preset: "year_first", Disc: layout.DiscFolder}.Normalize()
	m, up, broker := setupWith(t, audio.FFprobe{}, func(o *Options) { o.Layout = func() layout.Layout { return l } }, lib)
	ch, stop := broker.Subscribe()
	defer stop()
	j := reviewJob(t, m, up, ch, "c", simpleCue)
	a := waitAlbum(t, m, j.ID, func(a Album) bool { return a.Folder != "" })
	if a.Folder != "BAND/2004 - Record" || a.MergedInto != "BAND" {
		t.Fatalf("folder = %q merged = %q", a.Folder, a.MergedInto)
	}
	if _, err := m.Add(context.Background(), j.ID, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, ch, j.ID, StateDone)
	if done.Albums[0].Placed != "BAND/2004 - Record" {
		t.Fatalf("placed = %q", done.Albums[0].Placed)
	}
	if _, err := os.Stat(filepath.Join(lib, "BAND", "2004 - Record", "01 - First.flac")); err != nil {
		t.Fatal(err)
	}
}

func TestSingleGoesUnderSingles(t *testing.T) {
	needFFmpeg(t)
	lib := t.TempDir()
	m, up, broker := setup(t, audio.FFprobe{}, lib)
	ch, stop := broker.Subscribe()
	defer stop()
	ctx := context.Background()

	j := reviewJob(t, m, up, ch, "a", simpleCue)
	if _, err := m.SetSingle(ctx, j.ID, 0, true); err != nil {
		t.Fatal(err)
	}
	waitAlbum(t, m, j.ID, func(a Album) bool { return a.Folder == "Band/Singles/Record (2004)" })
	if _, err := m.Add(ctx, j.ID, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	done := waitState(t, ch, j.ID, StateDone)
	if done.Albums[0].Placed != "Band/Singles/Record (2004)" {
		t.Fatalf("album = %+v", done.Albums[0])
	}
	if _, err := os.Stat(filepath.Join(lib, "Band", "Singles", "Record (2004)", "01 - First.flac")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetSingle(ctx, j.ID, 0, false); !errors.Is(err, ErrAdded) {
		t.Fatalf("changing an added album err = %v", err)
	}
}

func TestAlbumsAddedTogetherShareOneRescan(t *testing.T) {
	needFFmpeg(t)
	lib := t.TempDir()
	var (
		mu    sync.Mutex
		asked []string
	)
	var hold atomic.Bool
	gate := make(chan struct{})
	m, up, broker := setupWith(t, audio.FFprobe{}, func(o *Options) {
		o.Layout = func() layout.Layout {
			if hold.Load() {
				<-gate
			}
			return layout.Default()
		}
		o.Rescan = func(_ context.Context, library string, rels []string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			asked = append(asked, library+"|"+strings.Join(rels, "|"))
			return "Home", nil
		}
	}, lib)
	ch, stop := broker.Subscribe()
	defer stop()
	ctx := context.Background()

	first := reviewJob(t, m, up, ch, "a", simpleCue)
	second := reviewJob(t, m, up, ch, "b", strings.ReplaceAll(strings.ReplaceAll(simpleCue, "Record", "Other"), "2004", "2005"))
	hold.Store(true)
	if _, err := m.Add(ctx, first.ID, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Add(ctx, second.ID, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	hold.Store(false)
	close(gate)

	want := "Asked Home to scan the 2 new folders."
	for _, id := range []string{first.ID, second.ID} {
		if a := waitAlbum(t, m, id, func(a Album) bool { return a.Rescan != "" }); a.Rescan != want || a.RescanErr {
			t.Fatalf("album = %+v", a)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0] != lib+"|Band/Record (2004)|Band/Other (2005)" {
		t.Fatalf("rescans = %q", asked)
	}
}
