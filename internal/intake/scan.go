package intake

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

type Scan struct {
	ctx     context.Context
	Root    string
	Files   []string
	byDir   map[string][]string
	claimed map[string]bool
	probes  map[string]probeResult
	prober  audio.Prober
	mu      sync.Mutex
}

type probeResult struct {
	info audio.Info
	err  error
}

func NewScan(ctx context.Context, root string, prober audio.Prober) (*Scan, error) {
	s := &Scan{ctx: ctx, Root: root, byDir: map[string][]string{}, claimed: map[string]bool{}, probes: map[string]probeResult{}, prober: prober}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if skipName(rel) {
			return nil
		}
		s.Files = append(s.Files, rel)
		s.byDir[path.Dir(rel)] = append(s.byDir[path.Dir(rel)], rel)
		return nil
	})
	sort.Strings(s.Files)
	for _, files := range s.byDir {
		sort.Slice(files, func(i, j int) bool { return naturalLess(files[i], files[j]) })
	}
	return s, err
}

func (s *Scan) Abs(rel string) string { return filepath.Join(s.Root, filepath.FromSlash(rel)) }

func (s *Scan) Dirs() []string {
	dirs := make([]string, 0, len(s.byDir))
	for d := range s.byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs
}

func (s *Scan) FilesIn(dir string, match func(string) bool) []string {
	var out []string
	for _, f := range s.byDir[dir] {
		if !s.claimed[f] && (match == nil || match(f)) {
			out = append(out, f)
		}
	}
	return out
}

func (s *Scan) Claim(rel ...string) {
	for _, r := range rel {
		s.claimed[r] = true
	}
}

func (s *Scan) Claimed(rel string) bool { return s.claimed[rel] }

func (s *Scan) ReadFile(rel string) ([]byte, error) { return os.ReadFile(s.Abs(rel)) }

func (s *Scan) Probe(rel string) (audio.Info, error) {
	s.mu.Lock()
	r, ok := s.probes[rel]
	s.mu.Unlock()
	if ok {
		return r.info, r.err
	}
	info, err := s.prober.Probe(s.ctx, s.Abs(rel))
	s.mu.Lock()
	s.probes[rel] = probeResult{info, err}
	s.mu.Unlock()
	return info, err
}

func (s *Scan) ProbeAll(workers int) {
	var files []string
	for _, f := range s.Files {
		if audio.IsAudioFile(f) {
			files = append(files, f)
		}
	}
	ch := make(chan string)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for f := range ch {
				s.Probe(f)
			}
		})
	}
	for _, f := range files {
		select {
		case ch <- f:
		case <-s.ctx.Done():
		}
	}
	close(ch)
	wg.Wait()
}

func isAudio(rel string) bool { return audio.IsAudioFile(rel) }

func hasExt(exts ...string) func(string) bool {
	return func(rel string) bool {
		return slices.Contains(exts, strings.ToLower(path.Ext(rel)))
	}
}

var isCue = hasExt(".cue")
var isImage = hasExt(".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp")
var isLog = hasExt(".log")

func stem(rel string) string {
	base := path.Base(rel)
	return strings.TrimSuffix(base, path.Ext(base))
}

func naturalLess(a, b string) bool {
	ai, bi := 0, 0
	for ai < len(a) && bi < len(b) {
		ca, cb := a[ai], b[bi]
		if isDigit(ca) && isDigit(cb) {
			as := ai
			for ai < len(a) && isDigit(a[ai]) {
				ai++
			}
			bs := bi
			for bi < len(b) && isDigit(b[bi]) {
				bi++
			}
			na, nb := strings.TrimLeft(a[as:ai], "0"), strings.TrimLeft(b[bs:bi], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		la, lb := toLower(ca), toLower(cb)
		if la != lb {
			return la < lb
		}
		ai++
		bi++
	}
	return len(a)-ai < len(b)-bi
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func toLower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}
