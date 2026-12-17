package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/library"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/lidarr"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/navidrome"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/update"
)

const (
	settingServerURL     = "server_url"
	settingServerKey     = "server_key"
	settingServerFolders = "server_folders"
	settingLibraries     = "libraries"
	settingLayout        = "layout"
	settingConvert       = "convert"
	settingID            = "companion_id"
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
	Updates  *update.Checker

	id string

	lidarrMu      sync.Mutex
	lidarrHandoff *lidarr.Handoff
	lidarrMissing string
	lidarrSkipped []lidarr.Skip

	mu        sync.RWMutex
	server    *media.Server
	serverURL string
	serverKey string
	serverErr error
	keyErr    error
	account   media.Account
	folders   []media.Folder
	checks    []library.Result
	tools     Tools
}

type Tools struct {
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
}

func New(cfg config.Config, st *store.Store, log *slog.Logger, version string, backends []media.Factory) *App {
	return &App{Cfg: cfg, Store: st, Log: log, Version: version, Backends: backends, Updates: update.New(version, log)}
}

func (a *App) Init(ctx context.Context) {
	a.findTools()
	a.loadID(ctx)
	var url string
	chosen := a.Store.Setting(ctx, settingServerURL, &url) == nil
	a.Store.Setting(ctx, settingServerKey, &a.serverKey)
	switch {
	case url != "":
		a.connect(ctx, url, a.serverKey)
	case !chosen && !a.Cfg.InContainer:
		a.autodetect(ctx)
	}
	a.RecheckLibraries()
}

func (a *App) loadID(ctx context.Context) {
	if a.Store.Setting(ctx, settingID, &a.id) == nil && a.id != "" {
		return
	}
	b := make([]byte, 16)
	rand.Read(b)
	a.id = hex.EncodeToString(b)
	if err := a.Store.SetSetting(ctx, settingID, a.id); err != nil {
		a.Log.Warn("companion id not saved", "err", err)
	}
}

func (a *App) ID() string { return a.id }

func (a *App) Name() string {
	if !a.Cfg.InContainer {
		if h, err := os.Hostname(); err == nil {
			return h
		}
	}
	return a.ServerStatus().Name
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
			a.Reconnect(ctx)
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
		s, err := a.detect(ctx, candidate, "")
		cancel()
		if err == nil {
			a.Log.Info("found a media server on this machine", "url", candidate, "type", s.Type())
			a.setServer(candidate, "", s, nil)
			return
		}
	}
}

func (a *App) Reconnect(ctx context.Context) {
	a.mu.RLock()
	url, key, connected, keyErr := a.serverURL, a.serverKey, a.server != nil, a.keyErr
	a.mu.RUnlock()
	if url != "" && (!connected || keyErr != nil && !lasting(keyErr)) {
		a.connect(ctx, url, key)
	}
}

func lasting(err error) bool {
	return errors.Is(err, media.ErrBadKey) || errors.Is(err, media.ErrNotAdmin) || errors.Is(err, navidrome.ErrTooOld)
}

func (a *App) detect(ctx context.Context, rawURL, key string) (*media.Server, error) {
	u, err := media.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	c := media.NewClient(u, a.Version)
	c.Key = key
	return media.Detect(ctx, a.Backends, c)
}

func (a *App) connect(ctx context.Context, rawURL, key string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := a.detect(ctx, rawURL, key)
	if err != nil {
		a.Log.Warn("media server not reachable", "url", rawURL, "err", err)
	} else {
		a.Log.Info("connected to media server", "url", rawURL, "type", s.Type(), "name", s.Info.Name)
	}
	a.setServer(rawURL, key, s, err)
}

func (a *App) setServer(url, key string, s *media.Server, err error) {
	var account media.Account
	var folders []media.Folder
	var keyErr error
	if s != nil && key != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if account, keyErr = s.Check(ctx); keyErr == nil {
			folders, keyErr = s.Folders(ctx)
		}
		cancel()
		if keyErr != nil {
			a.Log.Warn("the API key check failed", "err", keyErr)
		}
	}
	a.mu.Lock()
	a.serverURL, a.serverKey, a.server, a.serverErr = url, key, s, err
	a.account, a.folders, a.keyErr = account, folders, keyErr
	a.mu.Unlock()
}

func (a *App) Server() *media.Server {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.server
}

type ServerStatus struct {
	Configured bool            `json:"configured"`
	Reachable  bool            `json:"reachable"`
	URL        string          `json:"url,omitempty"`
	Type       string          `json:"type,omitempty"`
	Name       string          `json:"name,omitempty"`
	Version    string          `json:"version,omitempty"`
	Error      string          `json:"error,omitempty"`
	HasKey     bool            `json:"has_key"`
	KeyWorks   bool            `json:"key_works"`
	KeyError   string          `json:"key_error,omitempty"`
	Account    string          `json:"account,omitempty"`
	TooOld     bool            `json:"too_old,omitempty"`
	Folders    []media.Folder  `json:"folders,omitempty"`
	Mapping    []FolderMapping `json:"mapping,omitempty"`
}

type FolderMapping struct {
	Library string `json:"library"`
	Folder  string `json:"folder"`
}

func (a *App) ServerStatus() ServerStatus {
	libs := a.Libraries()
	a.mu.RLock()
	defer a.mu.RUnlock()
	st := ServerStatus{Configured: a.serverURL != "", URL: a.serverURL, HasKey: a.serverKey != ""}
	if a.server != nil {
		st.Reachable = true
		st.Type, st.Name, st.Version = a.server.Type(), a.server.Info.Name, a.server.Info.Version
		st.TooOld = st.Type == navidrome.Type && st.Name == "Navidrome" && navidrome.TooOld(st.Version)
		st.KeyWorks = st.HasKey && a.keyErr == nil
		if a.keyErr != nil {
			st.KeyError = sentence(a.keyErr)
		}
		if st.KeyWorks {
			st.Account, st.Folders = a.account.Name, a.folders
			for _, lib := range libs {
				st.Mapping = append(st.Mapping, FolderMapping{Library: lib, Folder: a.folderFor(lib).ID})
			}
		}
	}
	if a.serverErr != nil {
		st.Error = "The companion can't reach the server at this address."
	}
	return st
}

func sentence(err error) string {
	msg := err.Error()
	if msg == "" {
		return ""
	}
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

func (a *App) SetServer(ctx context.Context, rawURL, key string) (*media.Server, error) {
	u, err := media.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := a.detect(ctx, u.String(), key)
	if err != nil {
		return nil, err
	}
	if _, err := s.Check(ctx); err != nil {
		return nil, err
	}
	if err := a.Store.SetSetting(ctx, settingServerURL, u.String()); err != nil {
		return nil, err
	}
	if err := a.Store.SetSetting(ctx, settingServerKey, key); err != nil {
		return nil, err
	}
	a.setServer(u.String(), key, s, nil)
	return s, nil
}

func (a *App) DisconnectServer(ctx context.Context) error {
	if err := a.Store.SetSetting(ctx, settingServerURL, ""); err != nil {
		return err
	}
	if err := a.Store.SetSetting(ctx, settingServerKey, ""); err != nil {
		return err
	}
	a.setServer("", "", nil, nil)
	return nil
}

func (a *App) savedFolders() map[string]string {
	m := map[string]string{}
	a.Store.Setting(context.Background(), settingServerFolders, &m)
	return m
}

func (a *App) folderFor(lib string) media.Folder {
	if id, ok := a.savedFolders()[lib]; ok {
		if id == "" {
			return media.Folder{}
		}
		for _, f := range a.folders {
			if f.ID == id {
				return f
			}
		}
	}
	if len(a.folders) == 1 {
		return a.folders[0]
	}
	base := strings.ToLower(filepath.Base(lib))
	for _, f := range a.folders {
		if strings.ToLower(path.Base(strings.ReplaceAll(f.Path, `\`, "/"))) == base || strings.ToLower(f.Name) == base {
			return f
		}
	}
	return media.Folder{}
}

var ErrUnknownFolder = errors.New("pick one of the server's music folders")

func (a *App) SetServerFolder(ctx context.Context, lib, folder string) error {
	a.mu.RLock()
	known := folder == "" || slices.ContainsFunc(a.folders, func(f media.Folder) bool { return f.ID == folder })
	a.mu.RUnlock()
	if !known || !slices.Contains(a.Libraries(), lib) {
		return ErrUnknownFolder
	}
	m := a.savedFolders()
	m[lib] = folder
	return a.Store.SetSetting(ctx, settingServerFolders, m)
}

func (a *App) Rescan(ctx context.Context, lib string, rels []string) (string, error) {
	a.mu.RLock()
	s, works := a.server, a.server != nil && a.serverKey != "" && a.keyErr == nil
	var folder media.Folder
	if works {
		folder = a.folderFor(lib)
	}
	a.mu.RUnlock()
	if !works {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.Info.Name, s.Rescan(ctx, folder, rels)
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
