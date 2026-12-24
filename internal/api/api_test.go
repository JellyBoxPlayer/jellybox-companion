package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/devices"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/events"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/jobs"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/backends"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/uploads"
)

type fakeProber struct{}

func (fakeProber) Probe(_ context.Context, p string) (audio.Info, error) {
	if filepath.Ext(p) != ".flac" {
		return audio.Info{}, audio.ErrNoAudio
	}
	return audio.Info{Codec: "flac", Lossless: true, Duration: 120, SampleRate: 44100, Channels: 2, Tags: map[string]string{"album": "Test Album", "artist": "Tester"}}, nil
}

func fakeJellyfin() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"Id": "srv", "ServerName": "Home", "ProductName": "Jellyfin Server"})
	})
	mux.HandleFunc("GET /System/Info", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "key1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("GET /Library/VirtualFolders", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"Name":"Music","CollectionType":"music","Locations":["/data/music"]}]`))
	})
	return httptest.NewServer(mux)
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c *client) do(method, path string, body any, headers map[string]string) (int, []byte, http.Header) {
	c.t.Helper()
	var r io.Reader
	if b, ok := body.([]byte); ok {
		r = bytes.NewReader(b)
	} else if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	req.Header.Set("X-Jellybox-Companion", "1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out, resp.Header
}

func (c *client) json(method, path string, body any, want int, out any) {
	c.t.Helper()
	code, raw, _ := c.do(method, path, body, nil)
	if code != want {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, code, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: %v %s", method, path, err, raw)
		}
	}
}

func (c *client) tusUpload(name string, data []byte) string {
	c.t.Helper()
	meta := "filename " + base64.StdEncoding.EncodeToString([]byte(filepath.Base(name))) + ",relativePath " + base64.StdEncoding.EncodeToString([]byte(name))
	code, raw, h := c.do(http.MethodPost, "/api/v1/uploads/", []byte{}, map[string]string{
		"Tus-Resumable": "1.0.0", "Upload-Length": strconv.Itoa(len(data)), "Upload-Metadata": meta,
	})
	if code != http.StatusCreated {
		c.t.Fatalf("tus create = %d %s", code, raw)
	}
	loc := h.Get("Location")
	if !strings.HasPrefix(loc, "/api/v1/uploads/") {
		c.t.Fatalf("Location = %q, want a path without scheme or host so it works behind an https proxy", loc)
	}
	id := filepath.Base(loc)
	code, raw, _ = c.do(http.MethodPatch, loc, data, map[string]string{
		"Tus-Resumable": "1.0.0", "Upload-Offset": "0", "Content-Type": "application/offset+octet-stream",
	})
	if code != http.StatusNoContent {
		c.t.Fatalf("tus patch = %d %s", code, raw)
	}
	return id
}

func newTestServer(t *testing.T) (*client, func(string) *client, string) {
	c, nc, music, _ := newTestServerWithAccounts(t)
	return c, nc, music
}

func newTestServerWithAccounts(t *testing.T) (*client, func(string) *client, string, *accounts.Service) {
	c, nc, music, acc, _ := newTestServerWithJobs(t)
	return c, nc, music, acc
}

func newTestServerWithJobs(t *testing.T) (*client, func(string) *client, string, *accounts.Service, *jobs.Manager) {
	t.Helper()
	data, music := t.TempDir(), t.TempDir()
	cfg := config.Config{DataDir: data, WorkDir: filepath.Join(data, "work"), Workers: 1}
	st, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := app.New(cfg, st, log, "test", backends.All)
	a.Init(context.Background())
	up, _ := uploads.New(filepath.Join(cfg.WorkDir, "uploads"), 1<<30)
	broker := events.NewBroker()
	jm := jobs.NewManager(jobs.Options{Store: st, Uploads: up, Prober: fakeProber{}, Broker: broker, Libraries: a, Layout: a.Layout, Convert: a.Convert, WorkDir: cfg.WorkDir, Log: log})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	jm.Start(ctx, 1)
	acc := accounts.New(st)
	srv, err := New(a, acc, devices.New(st), jm, up, broker, fstest.MapFS{"index.html": {Data: []byte("<html>companion</html>")}})
	if err != nil {
		t.Fatal(err)
	}
	h, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(h)
	t.Cleanup(hs.Close)
	newClient := func(string) *client {
		jar, _ := cookiejar.New(nil)
		return &client{t: t, base: hs.URL, http: &http.Client{Jar: jar}}
	}
	return newClient(""), newClient, music, acc, jm
}

func TestFullFlow(t *testing.T) {
	jf := fakeJellyfin()
	defer jf.Close()
	c, newClient, music := newTestServer(t)

	var info infoView
	c.json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &info)
	if info.Step != "signup" || info.CanImport {
		t.Fatalf("first info = %+v", info)
	}

	c.json(http.MethodPost, "/api/v1/setup/server", map[string]string{"url": jf.URL}, http.StatusUnauthorized, nil)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "short"}, http.StatusBadRequest, nil)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)

	late := newClient("")
	late.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "eve", "password": "long enough"}, http.StatusForbidden, nil)
	late.json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &info)
	if info.Step != "login" {
		t.Fatalf("info for a stranger = %+v", info)
	}
	late.json(http.MethodPost, "/api/v1/session", map[string]string{"username": "owner", "password": "wrong one"}, http.StatusUnauthorized, nil)

	c.json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &info)
	if info.Step != "library" || info.User == nil || !info.User.Owner || info.Server.Configured {
		t.Fatalf("info after signup = %+v", info)
	}

	c.json(http.MethodPost, "/api/v1/uploads/", nil, http.StatusConflict, nil)

	var saved struct {
		Saved bool `json:"saved"`
	}
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{filepath.Join(music, "missing")}}, http.StatusOK, &saved)
	if saved.Saved {
		t.Fatal("a missing folder must not be saved")
	}
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{music}}, http.StatusOK, &saved)
	if !saved.Saved {
		t.Fatal("folder not saved")
	}
	c.json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &info)
	if !info.CanImport || info.Step != "" {
		t.Fatalf("info after folder = %+v", info)
	}
	if c.tusUpload("No Server/01.flac", []byte("x")) == "" {
		t.Fatal("upload without a media server failed")
	}

	c.json(http.MethodPost, "/api/v1/setup/server", map[string]string{"url": jf.URL}, http.StatusBadRequest, nil)
	c.json(http.MethodPost, "/api/v1/setup/server", map[string]string{"url": "http://127.0.0.1:1", "key": "key1"}, http.StatusBadGateway, nil)
	c.json(http.MethodPost, "/api/v1/setup/server", map[string]string{"url": jf.URL, "key": "wrong"}, http.StatusBadRequest, nil)
	c.json(http.MethodPost, "/api/v1/setup/server", map[string]string{"url": jf.URL, "key": "key1"}, http.StatusOK, nil)
	c.json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &info)
	if !info.CanImport || info.Server.Name != "Home" || !info.Server.KeyWorks || len(info.Server.Mapping) != 1 || info.Server.Mapping[0].Folder != "/data/music" {
		t.Fatalf("info after server = %+v", info)
	}
	var anon infoView
	newClient("").json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &anon)
	if anon.Server.URL != "" || anon.Server.Folders != nil {
		t.Fatalf("server details shown to a stranger: %+v", anon.Server)
	}

	id1 := c.tusUpload("Test Album/01 - One.flac", []byte("one"))
	id2 := c.tusUpload("Test Album/02 - Two.flac", []byte("two"))

	stranger := &client{t: t, base: c.base, http: &http.Client{}}
	for _, h := range []map[string]string{{"X-Emby-Token": "admin"}, {"Authorization": `MediaBrowser Token="admin"`}} {
		if code, _, _ := stranger.do(http.MethodGet, "/api/v1/jobs", nil, h); code != http.StatusUnauthorized {
			t.Fatalf("media server token %v = %d, want it ignored", h, code)
		}
	}

	var job jobs.Job
	c.json(http.MethodPost, "/api/v1/jobs", map[string]any{"uploads": []string{id1, id2}}, http.StatusCreated, &job)
	deadline := time.Now().Add(5 * time.Second)
	for job.State == jobs.StateAnalysing && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		c.json(http.MethodGet, "/api/v1/jobs/"+job.ID, nil, http.StatusOK, &job)
	}
	if job.State != jobs.StateReview || len(job.Albums) != 1 || len(job.Albums[0].Sources) != 2 || job.Albums[0].Preview.Title != "Test Album" {
		t.Fatalf("job = %+v", job)
	}

	c.json(http.MethodDelete, "/api/v1/jobs/"+job.ID, nil, http.StatusNoContent, nil)
	c.json(http.MethodGet, "/api/v1/jobs/"+job.ID, nil, http.StatusNotFound, nil)

	code, body, _ := c.do(http.MethodGet, "/some/page", nil, nil)
	if code != http.StatusOK || string(body) != "<html>companion</html>" {
		t.Fatalf("spa fallback = %d %s", code, body)
	}
	c.json(http.MethodGet, "/api/v1/nope", nil, http.StatusNotFound, nil)

	c.json(http.MethodDelete, "/api/v1/setup/server", nil, http.StatusNoContent, nil)
	c.json(http.MethodGet, "/api/v1/info", nil, http.StatusOK, &info)
	if info.Server.Configured || !info.CanImport {
		t.Fatalf("info after disconnect = %+v", info)
	}

	c.json(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent, nil)
	c.json(http.MethodGet, "/api/v1/jobs", nil, http.StatusUnauthorized, nil)
	c.json(http.MethodPost, "/api/v1/session", map[string]string{"username": "OWNER", "password": "long enough"}, http.StatusOK, nil)
	c.json(http.MethodGet, "/api/v1/jobs", nil, http.StatusOK, nil)
}

func TestCrossSiteSignupIsRefused(t *testing.T) {
	c, _, _ := newTestServer(t)
	req, _ := http.NewRequest(http.MethodPost, c.base+"/api/v1/signup", bytes.NewReader([]byte(`{"username":"eve","password":"long enough"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestPasswordResetSignsOut(t *testing.T) {
	c, _, _, acc := newTestServerWithAccounts(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	c.json(http.MethodGet, "/api/v1/session", nil, http.StatusOK, nil)
	if _, err := acc.ResetPassword(context.Background(), "owner"); err != nil {
		t.Fatal(err)
	}
	c.json(http.MethodGet, "/api/v1/session", nil, http.StatusUnauthorized, nil)
}

func TestSessionRenewsWhileUsed(t *testing.T) {
	c, _, _ := newTestServer(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	_, _, h := c.do(http.MethodGet, "/api/v1/session", nil, nil)
	if h.Get("Set-Cookie") != "" {
		t.Fatal("session renewed right after sign-in")
	}
	defer func(d time.Duration) { sessionRenewAfter = d }(sessionRenewAfter)
	sessionRenewAfter = 0
	_, _, h = c.do(http.MethodGet, "/api/v1/session", nil, nil)
	if !strings.Contains(h.Get("Set-Cookie"), "Max-Age=2592000") {
		t.Fatalf("Set-Cookie = %q, want a renewed 30-day cookie", h.Get("Set-Cookie"))
	}
}

func TestUploadInPiecesBehindAProxy(t *testing.T) {
	c, _, music := newTestServer(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{music}}, http.StatusOK, nil)

	code, raw, h := c.do(http.MethodPost, "/api/v1/uploads/", []byte{}, map[string]string{
		"Tus-Resumable": "1.0.0", "Upload-Length": "6",
		"X-Forwarded-Proto": "https", "X-Forwarded-Host": "import.example.com",
	})
	loc := h.Get("Location")
	if code != http.StatusCreated || !strings.HasPrefix(loc, "/api/v1/uploads/") {
		t.Fatalf("create = %d %s, Location = %q", code, raw, loc)
	}
	for i, piece := range []string{"one", "two"} {
		code, raw, h = c.do(http.MethodPatch, loc, []byte(piece), map[string]string{
			"Tus-Resumable": "1.0.0", "Upload-Offset": strconv.Itoa(i * 3), "Content-Type": "application/offset+octet-stream",
		})
		if want := strconv.Itoa(i*3 + 3); code != http.StatusNoContent || h.Get("Upload-Offset") != want {
			t.Fatalf("piece %d = %d %s, offset %q, want %q", i, code, raw, h.Get("Upload-Offset"), want)
		}
	}
}

func TestLayoutSettings(t *testing.T) {
	c, _, music := newTestServer(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	var got struct {
		Layout  struct{ Preset string }
		Presets []struct{ ID string }
	}
	c.json(http.MethodGet, "/api/v1/setup/layout", nil, http.StatusOK, &got)
	if got.Layout.Preset != "standard" || len(got.Presets) < 4 {
		t.Fatalf("layout = %+v", got)
	}
	var prev struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	c.json(http.MethodPost, "/api/v1/setup/layout/preview", map[string]string{"preset": "custom", "folder": "{albumartist}", "file": "{track}"}, http.StatusOK, &prev)
	if prev.OK || !strings.Contains(prev.Error, "{album}") {
		t.Fatalf("preview = %+v", prev)
	}
	c.json(http.MethodPut, "/api/v1/setup/layout", map[string]string{"preset": "custom", "folder": "{albumartist}", "file": "{track}"}, http.StatusBadRequest, nil)
	c.json(http.MethodPut, "/api/v1/setup/layout", map[string]string{"preset": "year_first", "disc": "cd"}, http.StatusOK, nil)
	c.json(http.MethodGet, "/api/v1/setup/layout", nil, http.StatusOK, &got)
	if got.Layout.Preset != "year_first" {
		t.Fatalf("not saved: %+v", got)
	}
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{music}}, http.StatusOK, nil)

	type rule struct{ Codec, Quality string }
	var conv struct {
		Settings struct{ Lossless, Lossy rule }
		Codecs   []struct{ ID string }
	}
	c.json(http.MethodGet, "/api/v1/setup/convert", nil, http.StatusOK, &conv)
	if conv.Settings.Lossless.Codec != "keep" || conv.Settings.Lossy.Codec != "keep" || len(conv.Codecs) < 5 {
		t.Fatalf("convert = %+v", conv)
	}
	keep := map[string]string{"codec": "keep"}
	c.json(http.MethodPut, "/api/v1/setup/convert", map[string]any{"lossless": map[string]string{"codec": "wma"}, "lossy": keep}, http.StatusBadRequest, nil)
	c.json(http.MethodPut, "/api/v1/setup/convert", map[string]any{"lossless": keep, "lossy": map[string]string{"codec": "flac", "quality": "256"}}, http.StatusBadRequest, nil)
	c.json(http.MethodPut, "/api/v1/setup/convert", map[string]any{"lossless": keep, "lossy": map[string]string{"codec": "opus", "quality": "320"}}, http.StatusBadRequest, nil)
	c.json(http.MethodPut, "/api/v1/setup/convert", map[string]any{"lossless": map[string]string{"codec": "mp3"}, "lossy": map[string]string{"codec": "aac", "quality": "192"}}, http.StatusOK, nil)
	c.json(http.MethodGet, "/api/v1/setup/convert", nil, http.StatusOK, &conv)
	if conv.Settings.Lossless.Quality != "v0" || conv.Settings.Lossy.Codec != "aac" {
		t.Fatalf("convert after save = %+v", conv.Settings)
	}
}
