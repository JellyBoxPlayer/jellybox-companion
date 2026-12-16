package jobs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uploadedlobster.com/mbtypes"
	mb "go.uploadedlobster.com/musicbrainzws2"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
)

type fakeHandoff struct {
	dir string
	err error

	mu       sync.Mutex
	imported []string
	files    []string
	download string
	release  string
}

func (f *fakeHandoff) HandoffDir() (string, bool) { return f.dir, f.dir != "" }

func (f *fakeHandoff) Import(_ context.Context, dir, downloadID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.imported = append(f.imported, dir)
	f.download = downloadID
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		f.files = append(f.files, e.Name())
	}
	sort.Strings(f.files)
	if len(f.files) > 0 {
		if info, err := (audio.FFprobe{}).Probe(context.Background(), filepath.Join(dir, f.files[0])); err == nil {
			f.release = info.Tag("musicbrainz_albumid", "musicbrainz album id")
		}
	}
	if f.err == nil {
		os.RemoveAll(dir)
	}
	return f.err
}

func cueRipDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Band - Record (2004) [FLAC]")
	os.MkdirAll(dir, 0o755)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "anoisesrc=d=4:r=44100", "-ac", "2", "-c:a", "pcm_s16le", filepath.Join(dir, "image.wav")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	os.WriteFile(filepath.Join(dir, "image.cue"), []byte(simpleCue), 0o644)
	return dir
}

func lidarrRelease(tracks int) mb.Release {
	sec := func(s int) mbtypes.Duration { return mbtypes.Duration{Duration: time.Duration(s) * time.Second} }
	var list []mb.Track
	for i := 1; i <= tracks; i++ {
		n := strconv.Itoa(i)
		list = append(list, mb.Track{ID: mbtypes.MBID("t" + n), Title: "Real " + n, Position: i, Length: sec(4 / tracks), Recording: mb.Recording{ID: mbtypes.MBID("r" + n)}})
	}
	return mb.Release{
		ID: "11111111-2222-3333-4444-555555555555", Title: "Real Record",
		ArtistCredit: mb.ArtistCredit{{Name: "Real Band", Artist: mb.Artist{ID: "a1"}}},
		Date:         mbtypes.PartialDate{Year: 2004},
		Media:        mb.MediaList{{Position: 1, Format: "CD", Tracks: list}},
	}
}

func lidarrSetup(t *testing.T, rel mb.Release, h *fakeHandoff) *Manager {
	t.Helper()
	m, _, _ := setupWith(t, audio.FFprobe{}, func(o *Options) {
		o.Matcher = &match.Matcher{Source: fakeMB{release: rel}}
		o.Handoff = h
		o.Rescan = func(context.Context, string, []string) (string, error) {
			t.Error("lidarr albums must not ask the media server to scan")
			return "", nil
		}
	}, t.TempDir())
	return m
}

func waitJob(t *testing.T, m *Manager, id string, ok func(j *Job) bool) *Job {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if j, err := m.Get(context.Background(), id); err == nil && ok(j) {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	j, _ := m.Get(context.Background(), id)
	t.Fatalf("job never reached the expected state: %+v", j)
	return nil
}

func TestCueRipFromLidarrIsSplitAndHandedBack(t *testing.T) {
	needFFmpeg(t)
	src := cueRipDir(t)
	h := &fakeHandoff{dir: t.TempDir()}
	m := lidarrSetup(t, lidarrRelease(2), h)

	j, err := m.FromLidarr(context.Background(), LidarrOrigin{DownloadID: "HASH1", Title: "Band - Record", ReleaseID: "11111111-2222-3333-4444-555555555555"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if j.Owner != LidarrOwner {
		t.Fatalf("owner = %q", j.Owner)
	}
	done := waitJob(t, m, j.ID, func(j *Job) bool {
		return j.State == StateDone || (len(j.Albums) > 0 && j.Albums[0].State == AlbumFailed)
	})
	if done.State != StateDone {
		t.Fatalf("job = %+v", done)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.imported) != 1 || h.download != "HASH1" || !strings.HasPrefix(h.imported[0], h.dir) {
		t.Fatalf("imports = %q download %q", h.imported, h.download)
	}
	if len(h.files) != 2 || !strings.Contains(h.files[0], "Real 1") || !strings.Contains(h.files[1], "Real 2") {
		t.Fatalf("handed over %q", h.files)
	}
	if h.release != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("release tag = %q", h.release)
	}
	if _, err := os.Stat(filepath.Join(src, "image.wav")); err != nil {
		t.Fatal("the download folder must stay untouched")
	}
}

func TestCueRipThatDoesNotFitLidarrsReleaseWaitsForReview(t *testing.T) {
	needFFmpeg(t)
	src := cueRipDir(t)
	h := &fakeHandoff{dir: t.TempDir()}
	m := lidarrSetup(t, lidarrRelease(3), h)

	j, err := m.FromLidarr(context.Background(), LidarrOrigin{DownloadID: "HASH2", Title: "Band - Record", ReleaseID: "11111111-2222-3333-4444-555555555555"}, src)
	if err != nil {
		t.Fatal(err)
	}
	got := waitJob(t, m, j.ID, func(j *Job) bool { return len(j.Albums) == 1 && j.Albums[0].Match != nil && !j.Albums[0].Matching })
	a := got.Albums[0]
	if a.State != "" || a.UseMatch || !strings.Contains(a.Match.Message, "doesn't fit the release Lidarr grabbed") {
		t.Fatalf("album = %+v match %+v", a, a.Match)
	}
	time.Sleep(200 * time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.imported) != 0 {
		t.Fatalf("nothing should be handed over, got %q", h.imported)
	}
}

func TestFailedLidarrImportMarksTheAlbumFailed(t *testing.T) {
	needFFmpeg(t)
	src := cueRipDir(t)
	h := &fakeHandoff{dir: t.TempDir(), err: context.DeadlineExceeded}
	m := lidarrSetup(t, lidarrRelease(2), h)

	j, err := m.FromLidarr(context.Background(), LidarrOrigin{DownloadID: "HASH3", ReleaseID: "11111111-2222-3333-4444-555555555555"}, src)
	if err != nil {
		t.Fatal(err)
	}
	got := waitJob(t, m, j.ID, func(j *Job) bool { return len(j.Albums) == 1 && j.Albums[0].State == AlbumFailed })
	a := got.Albums[0]
	if !strings.HasPrefix(a.Error, "Lidarr didn't take the album") || a.Converted {
		t.Fatalf("album = %+v", a)
	}
}
