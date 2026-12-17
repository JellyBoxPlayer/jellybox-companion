package lidarr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

type fakeLidarr struct {
	mu       sync.Mutex
	queue    []map[string]any
	commands []map[string]any
	polls    int
	result   string
	disk     map[string]string
}

func (f *fakeLidarr) server(t *testing.T) *httptest.Server {
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != "key1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			h(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/system/status", authed(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"appName":"Lidarr","version":"3.1.0.4875"}`))
	}))
	mux.HandleFunc("GET /api/v1/queue", authed(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		if r.URL.Query().Get("includeAlbum") != "true" {
			t.Error("queue must include albums")
		}
		start := min((page-1)*size, len(f.queue))
		end := min(start+size, len(f.queue))
		json.NewEncoder(w).Encode(map[string]any{"totalRecords": len(f.queue), "records": f.queue[start:end]})
	}))
	mux.HandleFunc("GET /api/v1/filesystem", authed(func(w http.ResponseWriter, r *http.Request) {
		l := Listing{Files: []Entry{}, Directories: []Entry{}}
		if local, ok := f.disk[r.URL.Query().Get("path")]; ok {
			entries, _ := os.ReadDir(local)
			for _, e := range entries {
				if e.IsDir() {
					l.Directories = append(l.Directories, Entry{Name: e.Name()})
				} else if info, err := e.Info(); err == nil {
					l.Files = append(l.Files, Entry{Name: e.Name(), Size: info.Size()})
				}
			}
		}
		json.NewEncoder(w).Encode(l)
	}))
	mux.HandleFunc("POST /api/v1/command", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		f.commands = append(f.commands, body)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id":7,"name":"DownloadedAlbumsScan","status":"queued","result":"unknown"}`))
	}))
	mux.HandleFunc("GET /api/v1/command/7", authed(func(w http.ResponseWriter, r *http.Request) {
		f.polls++
		if f.polls < 2 {
			w.Write([]byte(`{"id":7,"status":"started","result":"unknown"}`))
			return
		}
		if f.result == "successful" {
			f.queue = nil
		}
		w.Write([]byte(`{"id":7,"status":"completed","result":"` + f.result + `"}`))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func stuckItem(id, path string) map[string]any {
	return map[string]any{
		"id": 1, "title": "Band - Record (2004) [FLAC]", "status": "completed",
		"trackedDownloadState": "importFailed", "trackedDownloadStatus": "warning",
		"downloadId": id, "outputPath": path,
		"artist": map[string]any{"artistName": "Band"},
		"album": map[string]any{"id": 3, "title": "Record", "releases": []map[string]any{
			{"foreignReleaseId": "other", "trackCount": 12, "monitored": false},
			{"foreignReleaseId": "rel-1", "trackCount": 10, "monitored": true},
		}},
	}
}

func TestStatusAndBadKey(t *testing.T) {
	srv := (&fakeLidarr{}).server(t)
	ctx := context.Background()
	c, _ := New(srv.URL, "key1", "test")
	if s, err := c.Status(ctx); err != nil || s.Version != "3.1.0.4875" {
		t.Fatalf("status = %+v, %v", s, err)
	}
	bad, _ := New(srv.URL, "nope", "test")
	if _, err := bad.Status(ctx); !errors.Is(err, ErrBadKey) {
		t.Fatalf("bad key err = %v", err)
	}
}

func TestQueueReadsEveryPage(t *testing.T) {
	f := &fakeLidarr{}
	for i := range 230 {
		f.queue = append(f.queue, stuckItem(strconv.Itoa(i), "/downloads/x"))
	}
	c, _ := New(f.server(t).URL, "key1", "test")
	items, err := c.Queue(context.Background())
	if err != nil || len(items) != 230 || items[229].DownloadID != "229" {
		t.Fatalf("got %d items, %v", len(items), err)
	}
	if r := items[0].Album.MonitoredRelease(); r == nil || r.ForeignReleaseID != "rel-1" || r.TrackCount != 10 {
		t.Fatalf("monitored release = %+v", r)
	}
}

func TestImportWaitsForTheCommand(t *testing.T) {
	ctx := context.Background()
	f := &fakeLidarr{result: "successful", queue: []map[string]any{stuckItem("HASH", "/d")}}
	c, _ := New(f.server(t).URL, "key1", "test")
	c.poll = time.Millisecond
	if err := c.Import(ctx, "/handoff/job-0", "HASH", time.Minute); err != nil {
		t.Fatal(err)
	}
	cmd := f.commands[0]
	if cmd["name"] != "DownloadedAlbumsScan" || cmd["path"] != "/handoff/job-0" || cmd["downloadClientId"] != "HASH" || cmd["importMode"] != "move" {
		t.Fatalf("command = %v", cmd)
	}
	if queued, err := c.StillQueued(ctx, "HASH"); err != nil || queued {
		t.Fatalf("still queued = %v, %v", queued, err)
	}

	f2 := &fakeLidarr{result: "unsuccessful"}
	c2, _ := New(f2.server(t).URL, "key1", "test")
	c2.poll = time.Millisecond
	if err := c2.Import(ctx, "/handoff/job-0", "HASH", time.Minute); !errors.Is(err, ErrImportFail) {
		t.Fatalf("unsuccessful import err = %v", err)
	}
}

func TestManualPathMappings(t *testing.T) {
	dl, music := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(dl, "other", "X"), 0o755)
	os.MkdirAll(filepath.Join(music, "Band - Record"), 0o755)
	s := Settings{Downloads: []PathMapping{{Lidarr: "/downloads", Local: dl}, {Lidarr: "/downloads/music/", Local: music}}}
	cases := map[string]string{
		"/downloads/music/Band - Record": filepath.Join(music, "Band - Record"),
		"/downloads/other/X":             filepath.Join(dl, "other", "X"),
	}
	for in, want := range cases {
		if got, ok := s.LocalPath(in, nil, nil); !ok || got != want {
			t.Errorf("LocalPath(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := s.LocalPath("/downloads/other/missing", nil, nil); ok {
		t.Error("a mapped folder that doesn't exist must not be found")
	}
}

func TestDownloadsAreFoundByTheirPathEnding(t *testing.T) {
	mount := t.TempDir()
	os.MkdirAll(filepath.Join(mount, "music", "Band - Record"), 0o755)
	os.MkdirAll(filepath.Join(mount, "Other - Thing"), 0o755)
	roots := []string{t.TempDir(), mount}
	var s Settings

	if got, ok := s.LocalPath("/data/torrents/music/Band - Record", roots, nil); !ok || got != filepath.Join(mount, "music", "Band - Record") {
		t.Errorf("music download = %q %v", got, ok)
	}
	if got, ok := s.LocalPath(`D:\torrents\Other - Thing`, roots, nil); !ok || got != filepath.Join(mount, "Other - Thing") {
		t.Errorf("windows download = %q %v", got, ok)
	}
	same := filepath.Join(mount, "music", "Band - Record")
	if got, ok := s.LocalPath(same, nil, nil); !ok || got != same {
		t.Errorf("same path = %q %v", got, ok)
	}
	if _, ok := s.LocalPath("/data/torrents/Nowhere", roots, nil); ok {
		t.Error("a download that isn't mounted must not be found")
	}
}

func TestHandoffLidarrPath(t *testing.T) {
	h := Handoff{Local: "/music/.jellybox-import/lidarr", Lidarr: "/data/media/music/.jellybox-import/lidarr"}
	if got := h.LidarrPath("/music/.jellybox-import/lidarr/job-0"); got != "/data/media/music/.jellybox-import/lidarr/job-0" {
		t.Errorf("LidarrPath = %q", got)
	}
	win := Handoff{Local: "/music/.jellybox-import/lidarr", Lidarr: `M:\music\.jellybox-import\lidarr`}
	if got := win.LidarrPath("/music/.jellybox-import/lidarr/job-0"); got != `M:\music\.jellybox-import\lidarr\job-0` {
		t.Errorf("windows LidarrPath = %q", got)
	}
	if got := JoinPath("/data/music/", ".jellybox-import"); got != "/data/music/.jellybox-import" {
		t.Errorf("JoinPath = %q", got)
	}
}

func writeFiles(t *testing.T, dir string, names ...string) string {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(dir, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	return dir
}

func TestCueRip(t *testing.T) {
	cases := []struct {
		files []string
		want  bool
	}{
		{[]string{"image.flac", "image.cue", "cover.jpg", "rip.log"}, true},
		{[]string{"CD1/a.ape", "CD1/a.cue", "CD2/b.ape", "CD2/b.cue"}, true},
		{[]string{"01.flac", "02.flac", "03.flac", "album.cue"}, false},
		{[]string{"image.flac"}, false},
		{[]string{"image.cue"}, false},
		{[]string{"a/b/image.flac", "a/b/image.cue"}, true},
		{[]string{"Band/Record/Record CD One/a.flac", "Band/Record/Record CD One/a.cue", "Band/Record/Record CD Two/b.flac", "Band/Record/Record CD Two/b.cue", "Band/Record/Scans/Front.jpg"}, true},
		{[]string{"a/b/c/d/image.flac", "a/b/c/d/image.cue"}, false},
	}
	for _, c := range cases {
		if got := CueRip(writeFiles(t, t.TempDir(), c.files...)); got != c.want {
			t.Errorf("CueRip(%v) = %v", c.files, got)
		}
	}
}

func TestWatcherPicksUpStuckCueRipsOnce(t *testing.T) {
	dl := t.TempDir()
	writeFiles(t, filepath.Join(dl, "cue"), "image.flac", "image.cue")
	writeFiles(t, filepath.Join(dl, "tracks"), "01.flac", "02.flac")
	writeFiles(t, filepath.Join(dl, "busy"), "image.flac", "image.cue")

	busy := stuckItem("BUSY", "/downloads/busy")
	busy["status"] = "downloading"
	busy["trackedDownloadState"] = "downloading"
	pending := stuckItem("PENDING", "/downloads/cue")
	pending["trackedDownloadState"] = "importPending"
	pending["trackedDownloadStatus"] = "ok"
	unparsed := stuckItem("UNPARSED", "/downloads/cue")
	unparsed["trackedDownloadState"] = "importBlocked"
	delete(unparsed, "album")
	f := &fakeLidarr{queue: []map[string]any{
		unparsed, stuckItem("CUE", "/downloads/cue"), stuckItem("TRACKS", "/downloads/tracks"), busy, pending, stuckItem("GONE", "/downloads/missing"),
		stuckItem("ZIP", "/downloads/album.zip"),
	}, disk: map[string]string{
		"/downloads/cue": filepath.Join(dl, "cue"), "/downloads/tracks": filepath.Join(dl, "tracks"),
	}}
	srv := f.server(t)

	s := Settings{URL: srv.URL, Key: "key1"}
	var missing []string
	var skipped []Skip
	handled := map[string]string{}
	var got []Download
	w := &Watcher{
		Settings: func() Settings { return s },
		Roots:    func() []string { return []string{dl} },
		Missing:  func(p string) { missing = append(missing, p) },
		Skipped:  func(s []Skip) { skipped = s },
		Client:   func(s Settings) (*Client, error) { return New(s.URL, s.Key, "test") },
		Handled: func(context.Context) map[string]string {
			out := map[string]string{}
			for k, v := range handled {
				out[k] = v
			}
			return out
		},
		Mark: func(_ context.Context, id, job string) error { handled[id] = job; return nil },
		Sink: func(_ context.Context, d Download) (string, error) {
			got = append(got, d)
			return "job-" + d.DownloadID, nil
		},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if n := w.Check(context.Background()); n != 1 {
		t.Fatalf("started %d", n)
	}
	d := got[0]
	if d.DownloadID != "CUE" || d.Dir != filepath.Join(dl, "cue") || d.ReleaseID != "rel-1" || d.Tracks != 10 || d.Artist != "Band" || d.Album != "Record" {
		t.Fatalf("download = %+v", d)
	}
	if len(missing) != 1 || missing[0] != "/downloads/missing" {
		t.Fatalf("missing = %q", missing)
	}
	if handled["CUE"] != "job-CUE" {
		t.Fatalf("handled = %v", handled)
	}
	reasons := map[string]string{}
	for _, sk := range skipped {
		reasons[sk.DownloadID] = sk.Reason
	}
	want := map[string]string{"UNPARSED": ReasonNoAlbum, "TRACKS": ReasonNotCueRip, "ZIP": ReasonSingleFile}
	if len(reasons) != len(want) {
		t.Fatalf("skipped = %+v", skipped)
	}
	for id, r := range want {
		if reasons[id] != r {
			t.Errorf("%s skipped for %q, want %q", id, reasons[id], r)
		}
	}
	if n := w.Check(context.Background()); n != 0 {
		t.Fatalf("second check started %d", n)
	}

	s.Disabled = true
	delete(handled, "CUE")
	if n := w.Check(context.Background()); n != 0 {
		t.Fatalf("disabled watcher started %d", n)
	}
}

func TestAFolderWithTheSameNameButOtherFilesIsNotUsed(t *testing.T) {
	wrong, right := t.TempDir(), t.TempDir()
	writeFiles(t, filepath.Join(wrong, "FLAC"), "other.flac")
	writeFiles(t, filepath.Join(right, "FLAC"), "image.flac", "image.cue")
	listing := Listing{Files: []Entry{{Name: "image.cue", Size: 1}, {Name: "image.flac", Size: 1}}}
	verify := func(local string) bool { return SameContents(local, listing) }

	got, ok := Settings{}.LocalPath("/data/torrents/FLAC", []string{wrong, right}, verify)
	if !ok || got != filepath.Join(right, "FLAC") {
		t.Fatalf("found %q %v", got, ok)
	}
	if _, ok := (Settings{}).LocalPath("/data/torrents/FLAC", []string{wrong}, verify); ok {
		t.Fatal("only a folder with the same files may be used")
	}
}

func TestSameContents(t *testing.T) {
	dir := writeFiles(t, t.TempDir(), "image.flac", "image.cue", "CD2/b.flac")
	same := Listing{Files: []Entry{{Name: "image.flac", Size: 1}, {Name: "image.cue", Size: 1}}, Directories: []Entry{{Name: "CD2"}}}
	if !SameContents(dir, same) {
		t.Error("same files and folders must match")
	}
	cases := map[string]Listing{
		"other size":    {Files: []Entry{{Name: "image.flac", Size: 9}, {Name: "image.cue", Size: 1}}, Directories: []Entry{{Name: "CD2"}}},
		"missing file":  {Files: []Entry{{Name: "image.flac", Size: 1}}, Directories: []Entry{{Name: "CD2"}}},
		"extra file":    {Files: []Entry{{Name: "image.flac", Size: 1}, {Name: "image.cue", Size: 1}, {Name: "x.log", Size: 1}}, Directories: []Entry{{Name: "CD2"}}},
		"empty listing": {},
	}
	for name, l := range cases {
		if SameContents(dir, l) {
			t.Errorf("%s must not match", name)
		}
	}
}

func TestSingleFile(t *testing.T) {
	for p, want := range map[string]bool{
		"/d/album.zip": true, "/d/Album.RAR": true, "/d/image.flac": true, `D:\d\x.7z`: true,
		"/d/Band - Album": false, "/d/Album (2004) [FLAC]": false, "/d/v1.5": false,
	} {
		if SingleFile(p) != want {
			t.Errorf("SingleFile(%q) = %v", p, !want)
		}
	}
}
