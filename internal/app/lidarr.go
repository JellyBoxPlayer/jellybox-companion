package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/lidarr"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/place"
)

const (
	settingLidarr        = "lidarr"
	settingLidarrHandled = "lidarr_handled"
	handoffFolder        = "lidarr"
)

var (
	ErrNoLidarrFound    = errors.New("no Lidarr answered at the usual addresses")
	ErrHandoffMissing   = errors.New("the hand-off folder doesn't exist or isn't a folder")
	ErrHandoffReadOnly  = errors.New("the companion can't write to the hand-off folder")
	ErrDownloadsMissing = errors.New("a downloads folder in the path mappings doesn't exist here")
	ErrNoSharedFolder   = errors.New("none of Lidarr's root folders is the companion's music folder")
)

type LidarrStatus struct {
	Configured   bool                 `json:"configured"`
	Reachable    bool                 `json:"reachable"`
	URL          string               `json:"url,omitempty"`
	HasKey       bool                 `json:"has_key"`
	Version      string               `json:"version,omitempty"`
	Error        string               `json:"error,omitempty"`
	Handoff      *lidarr.Handoff      `json:"handoff,omitempty"`
	HandoffError string               `json:"handoff_error,omitempty"`
	RootFolders  []string             `json:"root_folders,omitempty"`
	ManualDir    string               `json:"manual_handoff,omitempty"`
	ManualAs     string               `json:"manual_handoff_as,omitempty"`
	Downloads    []lidarr.PathMapping `json:"downloads"`
	Missing      string               `json:"missing_download,omitempty"`
	Skipped      []lidarr.Skip        `json:"skipped,omitempty"`
	Disabled     bool                 `json:"disabled,omitempty"`
}

func (a *App) LidarrSettings() lidarr.Settings {
	var s lidarr.Settings
	a.Store.Setting(context.Background(), settingLidarr, &s)
	return s
}

func (a *App) LidarrClient(s lidarr.Settings) (*lidarr.Client, error) {
	return lidarr.New(s.URL, s.Key, a.Version)
}

func (a *App) lidarrCandidates() []string {
	out := []string{"http://lidarr:8686", "http://localhost:8686", "http://127.0.0.1:8686", "http://host.docker.internal:8686"}
	a.mu.RLock()
	server := a.serverURL
	a.mu.RUnlock()
	if u, err := url.Parse(server); err == nil && u.Hostname() != "" {
		c := "http://" + u.Hostname() + ":8686"
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

func (a *App) findLidarr(ctx context.Context, key string) (*lidarr.Client, error) {
	var badKey bool
	for _, candidate := range a.lidarrCandidates() {
		c, err := lidarr.New(candidate, key, a.Version)
		if err != nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err = c.Status(cctx)
		cancel()
		if err == nil {
			return c, nil
		}
		badKey = badKey || errors.Is(err, lidarr.ErrBadKey)
	}
	if badKey {
		return nil, lidarr.ErrBadKey
	}
	return nil, ErrNoLidarrFound
}

func (a *App) SetLidarr(ctx context.Context, s lidarr.Settings) (LidarrStatus, error) {
	old := a.LidarrSettings()
	s.URL, s.Key = strings.TrimSpace(s.URL), strings.TrimSpace(s.Key)
	if s.Key == "" {
		s.Key = old.Key
	}
	if s.Key == "" {
		return LidarrStatus{}, lidarr.ErrBadKey
	}
	var c *lidarr.Client
	var err error
	if s.URL == "" {
		c, err = a.findLidarr(ctx, s.Key)
	} else if c, err = a.LidarrClient(s); err == nil {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err = c.Status(cctx)
		cancel()
	}
	if err != nil {
		return LidarrStatus{}, err
	}
	s.URL = c.URL()

	s.Handoff, s.HandoffAs = strings.TrimSpace(s.Handoff), strings.TrimSpace(s.HandoffAs)
	if s.Handoff != "" {
		s.Handoff = filepath.Clean(s.Handoff)
		if err := checkWritable(s.Handoff); err != nil {
			return LidarrStatus{}, err
		}
	}
	var downloads []lidarr.PathMapping
	for _, m := range s.Downloads {
		m.Lidarr, m.Local = strings.TrimSpace(m.Lidarr), strings.TrimSpace(m.Local)
		if m.Lidarr == "" || m.Local == "" {
			continue
		}
		if st, err := os.Stat(m.Local); err != nil || !st.IsDir() {
			return LidarrStatus{}, fmt.Errorf("%w: %s", ErrDownloadsMissing, m.Local)
		}
		downloads = append(downloads, m)
	}
	s.Downloads = downloads
	if err := a.Store.SetSetting(ctx, settingLidarr, s); err != nil {
		return LidarrStatus{}, err
	}
	a.lidarrMu.Lock()
	a.lidarrHandoff, a.lidarrMissing, a.lidarrSkipped = nil, "", nil
	a.lidarrMu.Unlock()
	return a.LidarrStatus(ctx), nil
}

func checkWritable(dir string) error {
	if !filepath.IsAbs(dir) {
		return ErrHandoffMissing
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return ErrHandoffMissing
	}
	f, err := os.CreateTemp(dir, ".jellybox-write-check-*")
	if err != nil {
		return ErrHandoffReadOnly
	}
	f.Close()
	os.Remove(f.Name())
	return nil
}

func (a *App) DisconnectLidarr(ctx context.Context) error {
	a.lidarrMu.Lock()
	a.lidarrHandoff, a.lidarrMissing, a.lidarrSkipped = nil, "", nil
	a.lidarrMu.Unlock()
	return a.Store.SetSetting(ctx, settingLidarr, lidarr.Settings{})
}

func (a *App) markerName() string { return "jellybox-companion-" + a.id + ".marker" }

func (a *App) resolveHandoff(ctx context.Context, s lidarr.Settings, c *lidarr.Client) (lidarr.Handoff, []string, error) {
	if s.Handoff != "" {
		as := s.HandoffAs
		if as == "" {
			as = s.Handoff
		}
		return lidarr.Handoff{Local: s.Handoff, Lidarr: as}, nil, nil
	}
	roots, err := c.RootFolders(ctx)
	if err != nil {
		return lidarr.Handoff{}, nil, err
	}
	var paths []string
	for _, r := range roots {
		paths = append(paths, r.Path)
	}
	for _, lib := range a.Libraries() {
		staging := filepath.Join(lib, place.StagingDir)
		if err := os.MkdirAll(staging, 0o755); err != nil {
			continue
		}
		marker := a.markerName()
		if err := os.WriteFile(filepath.Join(staging, marker), nil, 0o644); err != nil {
			continue
		}
		for _, root := range paths {
			dir := lidarr.JoinPath(root, place.StagingDir)
			names, err := c.FileNames(ctx, dir)
			if err != nil || !slices.Contains(names, marker) {
				continue
			}
			return lidarr.Handoff{Local: filepath.Join(staging, handoffFolder), Lidarr: lidarr.JoinPath(dir, handoffFolder), Auto: true}, paths, nil
		}
	}
	return lidarr.Handoff{}, paths, ErrNoSharedFolder
}

func (a *App) handoff(ctx context.Context) (lidarr.Handoff, error) {
	a.lidarrMu.Lock()
	cached := a.lidarrHandoff
	a.lidarrMu.Unlock()
	if cached != nil {
		return *cached, os.MkdirAll(cached.Local, 0o755)
	}
	s := a.LidarrSettings()
	if !s.Configured() {
		return lidarr.Handoff{}, errors.New("Lidarr is not connected")
	}
	c, err := a.LidarrClient(s)
	if err != nil {
		return lidarr.Handoff{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	h, _, err := a.resolveHandoff(ctx, s, c)
	if err != nil {
		return h, err
	}
	if err := os.MkdirAll(h.Local, 0o755); err != nil {
		return h, err
	}
	a.lidarrMu.Lock()
	a.lidarrHandoff = &h
	a.lidarrMu.Unlock()
	return h, nil
}

func (a *App) LidarrStatus(ctx context.Context) LidarrStatus {
	s := a.LidarrSettings()
	st := LidarrStatus{Configured: s.Configured(), URL: s.URL, HasKey: s.Key != "", ManualDir: s.Handoff, ManualAs: s.HandoffAs, Downloads: s.Downloads, Disabled: s.Disabled}
	if st.Downloads == nil {
		st.Downloads = []lidarr.PathMapping{}
	}
	if !st.Configured {
		return st
	}
	c, err := a.LidarrClient(s)
	if err == nil {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		var v lidarr.Status
		if v, err = c.Status(cctx); err == nil {
			st.Reachable, st.Version = true, v.Version
		}
		cancel()
	}
	if err != nil {
		st.Error = sentence(err)
		return st
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	h, roots, err := a.resolveHandoff(cctx, s, c)
	cancel()
	st.RootFolders = roots
	if err != nil {
		st.HandoffError = sentence(err)
	} else {
		st.Handoff = &h
		a.lidarrMu.Lock()
		a.lidarrHandoff = &h
		a.lidarrMu.Unlock()
	}
	a.lidarrMu.Lock()
	st.Missing, st.Skipped = a.lidarrMissing, a.lidarrSkipped
	a.lidarrMu.Unlock()
	return st
}

func (a *App) LidarrMissing(lidarrPath string) {
	a.lidarrMu.Lock()
	a.lidarrMissing = lidarrPath
	a.lidarrMu.Unlock()
}

func (a *App) LidarrSkipped(skips []lidarr.Skip) {
	a.lidarrMu.Lock()
	a.lidarrSkipped = skips
	a.lidarrMu.Unlock()
}

func (a *App) LidarrHandled(ctx context.Context) map[string]string {
	m := map[string]string{}
	a.Store.Setting(ctx, settingLidarrHandled, &m)
	return m
}

func (a *App) MarkLidarrHandled(ctx context.Context, downloadID, jobID string) error {
	a.lidarrMu.Lock()
	defer a.lidarrMu.Unlock()
	m := a.LidarrHandled(ctx)
	m[downloadID] = jobID
	if a.lidarrMissing != "" {
		a.lidarrMissing = ""
	}
	return a.Store.SetSetting(ctx, settingLidarrHandled, m)
}

func (a *App) HandoffDir() (string, bool) {
	h, err := a.handoff(context.Background())
	if err != nil {
		a.Log.Warn("lidarr hand-off folder not found", "err", err)
		return "", false
	}
	return h.Local, true
}

func (a *App) Import(ctx context.Context, dir, downloadID string) error {
	s := a.LidarrSettings()
	if !s.Configured() {
		return errors.New("Lidarr is not connected")
	}
	c, err := a.LidarrClient(s)
	if err != nil {
		return err
	}
	h, err := a.handoff(ctx)
	if err != nil {
		return err
	}
	if err := c.Import(ctx, h.LidarrPath(dir), downloadID, 10*time.Minute); err != nil {
		return err
	}
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	queued, err := c.StillQueued(qctx, downloadID)
	if err != nil {
		return nil
	}
	if queued {
		return errors.New("Lidarr imported tracks but kept the download in its queue; some tracks probably didn't match the release it grabbed")
	}
	return nil
}
