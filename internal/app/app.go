package app

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/library"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

const (
	settingServerURL = "server_url"
	settingLibraries = "libraries"
	settingLayout    = "layout"
	settingConvert   = "convert"
)

var (
	ErrSetByStart = errors.New("this was set when the companion was started and can only be changed there")
	ErrNoFolders  = errors.New("pick at least one music folder")
)

type App struct {
	Cfg      config.Config
	Store    *store.Store
	Log      *slog.Logger
	Version  string
	Backends []media.Factory

	mu        sync.RWMutex
	server    *media.Server
	serverURL string
	serverErr error
	checks    []library.Result
	tools     Tools
}

type Tools struct {
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
}

func New(cfg config.Config, st *store.Store, log *slog.Logger, version string, backends []media.Factory) *App {
	return &App{Cfg: cfg, Store: st, Log: log, Version: version, Backends: backends}
}

func (a *App) Init(ctx context.Context) {
	a.findTools()
	var url string
	chosen := a.Store.Setting(ctx, settingServerURL, &url) == nil
	switch {
	case url != "":
		a.connect(ctx, url)
	case !chosen && !a.Cfg.InContainer:
		a.autodetect(ctx)
	}
	a.RecheckLibraries()
}

func (a *App) Run(ctx context.Context) {
	reconnect := time.NewTicker(30 * time.Second)
	recheck := time.NewTicker(10 * time.Minute)
	defer reconnect.Stop()
	defer recheck.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-reconnect.C:
			a.mu.RLock()
			url, connected := a.serverURL, a.server != nil
			a.mu.RUnlock()
			if !connected && url != "" {
				a.connect(ctx, url)
			}
		case <-recheck.C:
			a.RecheckLibraries()
		}
	}
}

func (a *App) findTools() {
	t := Tools{FFmpeg: a.Cfg.FFmpeg}
	if t.FFmpeg == "" {
		t.FFmpeg, _ = exec.LookPath("ffmpeg")
	}
	if t.FFmpeg != "" {
		next := filepath.Join(filepath.Dir(t.FFmpeg), "ffprobe"+filepath.Ext(t.FFmpeg))
		if p, err := exec.LookPath(next); err == nil {
			t.FFprobe = p
		}
	}
	if t.FFprobe == "" {
		t.FFprobe, _ = exec.LookPath("ffprobe")
	}
	a.mu.Lock()
	a.tools = t
	a.mu.Unlock()
}

func (a *App) Tools() Tools {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.tools
}

func (a *App) autodetect(ctx context.Context) {
	for _, candidate := range []string{"http://127.0.0.1:8096", "http://127.0.0.1:4533"} {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		s, err := a.detect(ctx, candidate)
		cancel()
		if err == nil {
			a.Log.Info("found a media server on this machine", "url", candidate, "type", s.Type())
			a.setServer(candidate, s, nil)
			return
		}
	}
}

func (a *App) detect(ctx context.Context, rawURL string) (*media.Server, error) {
	u, err := media.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	return media.Detect(ctx, a.Backends, media.NewClient(u, a.Version))
}

func (a *App) connect(ctx context.Context, rawURL string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := a.detect(ctx, rawURL)
	if err != nil {
		a.Log.Warn("media server not reachable", "url", rawURL, "err", err)
	} else {
		a.Log.Info("connected to media server", "url", rawURL, "type", s.Type(), "name", s.Info.Name)
	}
	a.setServer(rawURL, s, err)
}

func (a *App) setServer(url string, s *media.Server, err error) {
	a.mu.Lock()
	a.serverURL, a.server, a.serverErr = url, s, err
	a.mu.Unlock()
}

func (a *App) Server() *media.Server {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.server
}

type ServerStatus struct {
	Configured bool   `json:"configured"`
	Reachable  bool   `json:"reachable"`
	URL        string `json:"url,omitempty"`
	Type       string `json:"type,omitempty"`
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (a *App) ServerStatus() ServerStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	st := ServerStatus{Configured: a.serverURL != "", URL: a.serverURL}
	if a.server != nil {
		st.Reachable = true
		st.Type, st.Name, st.Version = a.server.Type(), a.server.Info.Name, a.server.Info.Version
	}
	if a.serverErr != nil {
		st.Error = "The companion can't reach the server at this address."
	}
	return st
}

func (a *App) SetServer(ctx context.Context, rawURL string) (*media.Server, error) {
	u, err := media.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := a.detect(ctx, u.String())
	if err != nil {
		return nil, err
	}
	if err := a.Store.SetSetting(ctx, settingServerURL, u.String()); err != nil {
		return nil, err
	}
	a.setServer(u.String(), s, nil)
	return s, nil
}

func (a *App) DisconnectServer(ctx context.Context) error {
	if err := a.Store.SetSetting(ctx, settingServerURL, ""); err != nil {
		return err
	}
	a.setServer("", nil, nil)
	return nil
}

func (a *App) Libraries() []string {
	if a.Cfg.LibraryFromEnv {
		return a.Cfg.Libraries
	}
	var paths []string
	if err := a.Store.Setting(context.Background(), settingLibraries, &paths); err != nil {
		return nil
	}
	return paths
}

func (a *App) SetLibraries(ctx context.Context, paths []string) ([]library.Result, error) {
	if a.Cfg.LibraryFromEnv {
		return nil, ErrSetByStart
	}
	var clean []string
	seen := map[string]bool{}
	for _, p := range paths {
		p = filepath.Clean(p)
		if p != "." && !seen[p] {
			seen[p] = true
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return nil, ErrNoFolders
	}
	results := make([]library.Result, len(clean))
	ok := true
	for i, p := range clean {
		results[i] = a.CheckPath(p)
		ok = ok && results[i].OK
	}
	if !ok {
		return results, nil
	}
	if err := a.Store.SetSetting(ctx, settingLibraries, clean); err != nil {
		return nil, err
	}
	a.RecheckLibraries()
	return results, nil
}

func (a *App) CheckPath(p string) library.Result {
	return library.Check(p, library.Env{InContainer: a.Cfg.InContainer})
}

func (a *App) RecheckLibraries() []library.Result {
	paths := a.Libraries()
	results := []library.Result{}
	if len(paths) == 0 {
		results = append(results, a.CheckPath(""))
	}
	for _, p := range paths {
		results = append(results, a.CheckPath(p))
	}
	a.mu.Lock()
	a.checks = results
	a.mu.Unlock()
	for _, r := range results {
		for _, p := range r.Problems {
			if p.Level == library.Error {
				a.Log.Warn("music folder problem", "path", r.Path, "problem", p.Message)
			}
		}
	}
	return results
}

func (a *App) LibrariesOK() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, c := range a.checks {
		if !c.OK {
			return false
		}
	}
	return len(a.checks) > 0
}

type setting[T any] interface {
	Normalize() T
	Validate() error
}

func load[T setting[T]](st *store.Store, key string, fallback T) T {
	var v T
	if st.Setting(context.Background(), key, &v) != nil {
		return fallback
	}
	v = v.Normalize()
	if v.Validate() != nil {
		return fallback
	}
	return v
}

func save[T setting[T]](ctx context.Context, st *store.Store, key string, v T) (T, error) {
	v = v.Normalize()
	if err := v.Validate(); err != nil {
		return v, err
	}
	return v, st.SetSetting(ctx, key, v)
}

func (a *App) Layout() layout.Layout {
	return load(a.Store, settingLayout, layout.Default())
}

func (a *App) SetLayout(ctx context.Context, l layout.Layout) (layout.Layout, error) {
	return save(ctx, a.Store, settingLayout, l)
}

func (a *App) Convert() convert.Settings {
	return load(a.Store, settingConvert, convert.Default())
}

func (a *App) SetConvert(ctx context.Context, c convert.Settings) (convert.Settings, error) {
	return save(ctx, a.Store, settingConvert, c)
}
