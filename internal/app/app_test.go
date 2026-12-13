package app_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/backends"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

func jellyfin(t *testing.T, starting *atomic.Bool) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"Id":"srv1","ServerName":"Home","ProductName":"Jellyfin Server","Version":"10.11.0"}`))
	})
	mux.HandleFunc("GET /System/Info", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case starting.Load():
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.Header.Get("X-Emby-Token") != "key1":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.Write([]byte("{}"))
		}
	})
	mux.HandleFunc("GET /Library/VirtualFolders", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"Name":"Music","CollectionType":"music","Locations":["/data/music"]}]`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func start(t *testing.T, data string) *app.App {
	st, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a := app.New(config.Config{DataDir: data}, st, slog.New(slog.NewTextHandler(io.Discard, nil)), "test", backends.All)
	a.Init(context.Background())
	return a
}

func TestKeyWorksAgainAfterServerFinishesStarting(t *testing.T) {
	var starting atomic.Bool
	jf := jellyfin(t, &starting)
	data := t.TempDir()

	a := start(t, data)
	if _, err := a.SetServer(context.Background(), jf.URL, "key1"); err != nil {
		t.Fatal(err)
	}
	a.Store.Close()

	starting.Store(true)
	a = start(t, data)
	st := a.ServerStatus()
	if !st.HasKey || st.KeyWorks {
		t.Fatalf("while the server starts: has_key=%v key_works=%v", st.HasKey, st.KeyWorks)
	}

	starting.Store(false)
	a.Reconnect(context.Background())
	if st := a.ServerStatus(); !st.KeyWorks {
		t.Fatalf("key still not working after the server came up: %+v", st)
	}
}

func TestWrongKeyIsNotRetried(t *testing.T) {
	var starting atomic.Bool
	jf := jellyfin(t, &starting)
	data := t.TempDir()
	a := start(t, data)
	if _, err := a.SetServer(context.Background(), jf.URL, "key1"); err != nil {
		t.Fatal(err)
	}
	a.Store.SetSetting(context.Background(), "server_key", "wrong")
	a.Store.Close()

	a = start(t, data)
	if st := a.ServerStatus(); st.KeyWorks || st.KeyError == "" {
		t.Fatalf("wrong key accepted: %+v", st)
	}
}
