package lidarr

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

type PathMapping struct {
	Lidarr string `json:"lidarr"`
	Local  string `json:"local"`
}

type Settings struct {
	URL       string        `json:"url"`
	Key       string        `json:"key"`
	Handoff   string        `json:"handoff"`
	HandoffAs string        `json:"handoff_as,omitempty"`
	Downloads []PathMapping `json:"downloads,omitempty"`
	Disabled  bool          `json:"disabled,omitempty"`
}

func (s Settings) Configured() bool { return s.URL != "" && s.Key != "" }

func slashed(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

func swapPrefix(p, from, to string) (string, bool) {
	p, from = slashed(p), slashed(from)
	if from == "" {
		return "", false
	}
	if p == from {
		return to, true
	}
	if strings.HasPrefix(p, strings.TrimRight(from, "/")+"/") {
		return filepath.Join(to, filepath.FromSlash(strings.TrimPrefix(p, strings.TrimRight(from, "/")+"/"))), true
	}
	return "", false
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func (s Settings) LocalPath(lidarrPath string, roots []string, verify func(local string) bool) (string, bool) {
	best, bestLen := "", -1
	for _, m := range s.Downloads {
		if out, ok := swapPrefix(lidarrPath, m.Lidarr, m.Local); ok && len(m.Lidarr) > bestLen {
			best, bestLen = out, len(m.Lidarr)
		}
	}
	if bestLen >= 0 {
		return best, isDir(best)
	}
	same := filepath.FromSlash(slashed(lidarrPath))
	if isDir(same) {
		return same, true
	}
	parts := strings.Split(strings.Trim(slashed(lidarrPath), "/"), "/")
	for k := 1; k < len(parts); k++ {
		tail := filepath.Join(parts[k:]...)
		for _, root := range roots {
			if cand := filepath.Join(root, tail); isDir(cand) && (verify == nil || verify(cand)) {
				return cand, true
			}
		}
	}
	return "", false
}

func SameContents(local string, l Listing) bool {
	if len(l.Files)+len(l.Directories) == 0 {
		return false
	}
	entries, err := os.ReadDir(local)
	if err != nil {
		return false
	}
	want := map[string]int64{}
	for _, f := range l.Files {
		want["f:"+f.Name] = f.Size
	}
	for _, d := range l.Directories {
		want["d:"+d.Name] = -1
	}
	seen := 0
	for _, e := range entries {
		key, size := "d:"+e.Name(), int64(-1)
		if !e.IsDir() {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			key, size = "f:"+e.Name(), info.Size()
		}
		w, ok := want[key]
		if !ok || w != size {
			return false
		}
		seen++
	}
	return seen == len(want)
}

var singleFileExt = []string{".zip", ".rar", ".7z", ".tar", ".gz", ".iso"}

func SingleFile(lidarrPath string) bool {
	ext := strings.ToLower(path.Ext(slashed(lidarrPath)))
	return audio.IsAudioFile(lidarrPath) || slices.Contains(singleFileExt, ext)
}

type Handoff struct {
	Local  string `json:"local"`
	Lidarr string `json:"lidarr"`
	Auto   bool   `json:"auto"`
}

func (h Handoff) LidarrPath(local string) string {
	if h.Lidarr == "" || h.Local == "" {
		return local
	}
	rel, err := filepath.Rel(h.Local, local)
	if err != nil || strings.HasPrefix(rel, "..") {
		return local
	}
	return JoinPath(h.Lidarr, strings.Split(filepath.ToSlash(rel), "/")...)
}

var skippedMounts = []string{"/proc", "/sys", "/dev", "/run", "/boot", "/etc", "/usr", "/var/lib", "/tmp", "/snap"}

func MountRoots() []string {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	var roots []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		mp := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(f[4])
		if mp == "/" || seen[mp] || !isDir(mp) {
			continue
		}
		skip := false
		for _, s := range skippedMounts {
			if mp == s || strings.HasPrefix(mp, s+"/") {
				skip = true
				break
			}
		}
		if !skip {
			seen[mp] = true
			roots = append(roots, mp)
		}
	}
	return roots
}

const maxDepth = 3

func CueRip(dir string) bool {
	cues, tracks := 0, 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if rel != "." && strings.Count(filepath.ToSlash(rel), "/") >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case strings.EqualFold(path.Ext(d.Name()), ".cue"):
			cues++
		case audio.IsAudioFile(d.Name()):
			tracks++
		}
		return nil
	})
	return cues > 0 && tracks > 0 && tracks <= cues
}

type Download struct {
	DownloadID string
	Title      string
	Artist     string
	Album      string
	ReleaseID  string
	Tracks     int
	Dir        string
}

type Sink func(ctx context.Context, d Download) (string, error)

type Skip struct {
	DownloadID string `json:"download_id"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	Reason     string `json:"reason"`
}

const (
	ReasonNoAlbum    = "Lidarr didn't match it to an album, so it can't be handed back."
	ReasonSingleFile = "It's a single file, not a folder with a cue sheet."
	ReasonNotCueRip  = "There's no cue sheet with a disc image in it, so it's left to Lidarr."
)

type Watcher struct {
	Settings func() Settings
	Roots    func() []string
	Missing  func(lidarrPath string)
	Skipped  func(skips []Skip)
	Client   func(Settings) (*Client, error)
	Handled  func(ctx context.Context) map[string]string
	Mark     func(ctx context.Context, downloadID, jobID string) error
	Sink     Sink
	Log      *slog.Logger
	Every    time.Duration

	logged map[string]string
}

func (w *Watcher) Run(ctx context.Context) {
	every := w.Every
	if every == 0 {
		every = 2 * time.Minute
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		w.Check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (w *Watcher) Check(ctx context.Context) int {
	s := w.Settings()
	if !s.Configured() || s.Disabled {
		return 0
	}
	c, err := w.Client(s)
	if err != nil {
		return 0
	}
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	items, err := c.Queue(qctx)
	cancel()
	if err != nil {
		w.Log.Warn("lidarr queue not read", "err", err)
		return 0
	}
	var roots []string
	if w.Roots != nil {
		roots = w.Roots()
	}
	handled := w.Handled(ctx)
	started := 0
	skips := []Skip{}
	skip := func(q QueueItem, reason string) {
		skips = append(skips, Skip{DownloadID: q.DownloadID, Title: q.Title, Path: q.OutputPath, Reason: reason})
		if w.logged == nil {
			w.logged = map[string]string{}
		}
		if w.logged[q.DownloadID] != reason {
			w.logged[q.DownloadID] = reason
			w.Log.Info("lidarr download not picked up", "download", q.DownloadID, "title", q.Title, "path", q.OutputPath, "reason", reason)
		}
	}
	defer func() {
		if w.Skipped != nil {
			w.Skipped(skips)
		}
	}()
	for _, q := range items {
		if !q.Stuck() || handled[q.DownloadID] != "" {
			continue
		}
		if SingleFile(q.OutputPath) {
			skip(q, ReasonSingleFile)
			continue
		}
		if q.Album == nil {
			skip(q, ReasonNoAlbum)
			continue
		}
		var listing *Listing
		verify := func(local string) bool {
			if listing == nil {
				lctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				l, err := c.List(lctx, q.OutputPath)
				cancel()
				if err != nil {
					l = Listing{}
				}
				listing = &l
			}
			return SameContents(local, *listing)
		}
		dir, ok := s.LocalPath(q.OutputPath, roots, verify)
		if !ok {
			w.Log.Debug("lidarr download folder not visible", "download", q.DownloadID, "path", q.OutputPath)
			if w.Missing != nil {
				w.Missing(q.OutputPath)
			}
			continue
		}
		if !CueRip(dir) {
			skip(q, ReasonNotCueRip)
			continue
		}
		d := Download{DownloadID: q.DownloadID, Title: q.Title, Dir: dir}
		if q.Artist != nil {
			d.Artist = q.Artist.ArtistName
		}
		if q.Album != nil {
			d.Album = q.Album.Title
			if r := q.Album.MonitoredRelease(); r != nil {
				d.ReleaseID, d.Tracks = r.ForeignReleaseID, r.TrackCount
			}
		}
		jobID, err := w.Sink(ctx, d)
		if err != nil {
			skip(q, "The import didn't start: "+err.Error()+".")
			continue
		}
		if err := w.Mark(ctx, q.DownloadID, jobID); err != nil {
			w.Log.Warn("lidarr download not marked as handled", "download", q.DownloadID, "err", err)
		}
		handled[q.DownloadID] = jobID
		w.Log.Info("picked up a cue rip from lidarr", "download", q.DownloadID, "title", q.Title, "job", jobID)
		started++
	}
	return started
}
