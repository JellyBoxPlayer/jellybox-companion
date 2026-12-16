package app_test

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
	"strings"
	"sync"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/lidarr"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/backends"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

type fakeLidarr struct {
	mu     sync.Mutex
	root   string
	sees   string
	path   string
	keep   bool
	queued bool
}

func (f *fakeLidarr) server(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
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
	mux.HandleFunc("GET /api/v1/system/status", auth(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"appName":"Lidarr","version":"3.1.0"}`))
	}))
	mux.HandleFunc("GET /api/v1/rootfolder", auth(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{{"path": "/data/other"}, {"path": f.root}})
	}))
	mux.HandleFunc("GET /api/v1/filesystem", auth(func(w http.ResponseWriter, r *http.Request) {
		files := []map[string]string{}
		p := r.URL.Query().Get("path")
		if f.sees != "" && strings.HasPrefix(p, f.root) {
			entries, _ := os.ReadDir(filepath.Join(f.sees, strings.TrimPrefix(p, f.root)))
			for _, e := range entries {
				if !e.IsDir() {
					files = append(files, map[string]string{"name": e.Name()})
				}
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"directories": []any{}, "files": files})
	}))
	mux.HandleFunc("POST /api/v1/command", auth(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		f.path = body["path"]
		f.queued = f.keep
		w.Write([]byte(`{"id":1,"status":"completed","result":"successful"}`))
	}))
	mux.HandleFunc("GET /api/v1/queue", auth(func(w http.ResponseWriter, r *http.Request) {
		if f.queued {
			w.Write([]byte(`{"totalRecords":1,"records":[{"downloadId":"HASH","trackedDownloadState":"importPending"}]}`))
			return
		}
		w.Write([]byte(`{"totalRecords":0,"records":[]}`))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func startWithLibrary(t *testing.T, lib string) *app.App {
	data := t.TempDir()
	st, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := app.New(config.Config{DataDir: data, Libraries: []string{lib}, LibraryFromEnv: true}, st, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", backends.All)
	a.Init(context.Background())
	return a
}

func TestOnlyTheKeyIsNeededWhenLidarrSharesTheMusicFolder(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	f := &fakeLidarr{root: "/data/media/music", sees: music}
	srv := f.server(t)
	a := startWithLibrary(t, music)

	if _, err := a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL, Key: "wrong"}); !errors.Is(err, lidarr.ErrBadKey) {
		t.Fatalf("wrong key err = %v", err)
	}
	st, err := a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL, Key: "key1"})
	if err != nil || !st.Reachable || st.Version != "3.1.0" || !st.HasKey {
		t.Fatalf("status = %+v, %v", st, err)
	}
	want := lidarr.Handoff{Local: filepath.Join(music, ".jellybox-import", "lidarr"), Lidarr: "/data/media/music/.jellybox-import/lidarr", Auto: true}
	if st.Handoff == nil || *st.Handoff != want || st.HandoffError != "" {
		t.Fatalf("hand-off = %+v (%s)", st.Handoff, st.HandoffError)
	}
	if dir, ok := a.HandoffDir(); !ok || dir != want.Local {
		t.Fatalf("hand-off dir = %q %v", dir, ok)
	}
	if st, err := os.Stat(want.Local); err != nil || !st.IsDir() {
		t.Fatal("the hand-off folder must be created")
	}

	if err := a.Import(ctx, filepath.Join(want.Local, "job-0"), "HASH"); err != nil {
		t.Fatal(err)
	}
	if f.path != "/data/media/music/.jellybox-import/lidarr/job-0" {
		t.Fatalf("lidarr was given %q", f.path)
	}
	f.mu.Lock()
	f.keep = true
	f.mu.Unlock()
	if err := a.Import(ctx, filepath.Join(want.Local, "job-1"), "HASH"); err == nil {
		t.Fatal("a download still in Lidarr's queue must count as not imported")
	}

	if _, err := a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL}); err != nil {
		t.Fatalf("saving without retyping the key: %v", err)
	}
	if s := a.LidarrSettings(); s.Key != "key1" {
		t.Fatalf("settings = %+v", s)
	}
}

func TestHandoffNeedsAFolderBothCanSee(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	srv := (&fakeLidarr{root: "/data/media/music"}).server(t)
	a := startWithLibrary(t, music)

	st, err := a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL, Key: "key1"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Handoff != nil || st.HandoffError == "" || len(st.RootFolders) != 2 {
		t.Fatalf("status = %+v", st)
	}
	if _, ok := a.HandoffDir(); ok {
		t.Fatal("no hand-off folder without a shared folder")
	}

	shared := t.TempDir()
	if _, err := a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL, Handoff: filepath.Join(shared, "missing")}); !errors.Is(err, app.ErrHandoffMissing) {
		t.Fatalf("missing hand-off err = %v", err)
	}
	if _, err := a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL, Downloads: []lidarr.PathMapping{{Lidarr: "/downloads", Local: "/nowhere/at/all"}}}); !errors.Is(err, app.ErrDownloadsMissing) {
		t.Fatalf("missing downloads err = %v", err)
	}
	st, err = a.SetLidarr(ctx, lidarr.Settings{URL: srv.URL, Handoff: shared, HandoffAs: "/handoff"})
	if err != nil || st.Handoff == nil || st.Handoff.Auto || st.Handoff.Lidarr != "/handoff" {
		t.Fatalf("manual hand-off = %+v, %v", st.Handoff, err)
	}
}

func TestLidarrHandledIsRemembered(t *testing.T) {
	ctx := context.Background()
	a := start(t, t.TempDir())
	a.LidarrMissing("/downloads/x")
	if err := a.MarkLidarrHandled(ctx, "HASH", "job1"); err != nil {
		t.Fatal(err)
	}
	if got := a.LidarrHandled(ctx); got["HASH"] != "job1" {
		t.Fatalf("handled = %v", got)
	}
}
