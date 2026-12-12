package intake

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

type Detector interface {
	Detect(s *Scan) (albums []Album, warnings []string)
}

var Detectors = []Detector{
	CueImageDetector{},
	EmbeddedCueDetector{},
	TracksDetector{},
}

func Analyze(ctx context.Context, root string, prober audio.Prober) (Result, error) {
	s, err := NewScan(ctx, root, prober)
	if err != nil {
		return Result{}, err
	}
	s.ProbeAll(4)
	res := Result{Albums: []Album{}, Ignored: []string{}, Warnings: []string{}}
	for _, d := range Detectors {
		albums, warnings := d.Detect(s)
		res.Albums = append(res.Albums, albums...)
		res.Warnings = append(res.Warnings, warnings...)
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
	}
	res.Albums = mergeDiscs(res.Albums)
	for i := range res.Albums {
		a := &res.Albums[i]
		a.Cover = pickCover(s, a.Dir)
		if a.Log == "" {
			if logs := s.FilesIn(a.Dir, isLog); len(logs) > 0 {
				a.Log = logs[0]
			}
		}
		if a.Cover != "" {
			s.Claim(a.Cover)
		}
		if a.Log != "" {
			s.Claim(a.Log)
		}
		if a.Warnings == nil {
			a.Warnings = []string{}
		}
	}
	sort.SliceStable(res.Albums, func(i, j int) bool { return naturalLess(res.Albums[i].Dir, res.Albums[j].Dir) })
	for _, f := range s.Files {
		if !s.Claimed(f) && !isImage(f) && !isLog(f) {
			res.Ignored = append(res.Ignored, f)
		}
	}
	return res, nil
}

var discDir = regexp.MustCompile(`(?i)^(?:cd|disc|disk|dvd)\s*[-_. ]?\s*(\d{1,2})\b`)

func discNumber(dir string) (int, bool) {
	m := discDir.FindStringSubmatch(path.Base(dir))
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, n > 0
}

func mergeDiscs(albums []Album) []Album {
	var out []Album
	byParent := map[string]int{}
	for _, a := range albums {
		n, ok := discNumber(a.Dir)
		if !ok {
			out = append(out, a)
			continue
		}
		for i := range a.Sources {
			a.Sources[i].Disc = n
		}
		for i := range a.Preview.Tracks {
			a.Preview.Tracks[i].Disc = n
		}
		parent := path.Dir(a.Dir)
		key := parent + "\x00" + a.Kind
		if idx, seen := byParent[key]; seen {
			m := &out[idx]
			m.Sources = append(m.Sources, a.Sources...)
			m.Preview.Tracks = append(m.Preview.Tracks, a.Preview.Tracks...)
			m.Warnings = append(m.Warnings, a.Warnings...)
			if m.Cue == "" {
				m.Cue = a.Cue
			}
			if m.Log == "" {
				m.Log = a.Log
			}
			continue
		}
		a.Dir = parent
		byParent[key] = len(out)
		out = append(out, a)
	}
	for i := range out {
		p := &out[i].Preview
		sort.SliceStable(p.Tracks, func(a, b int) bool {
			if p.Tracks[a].Disc != p.Tracks[b].Disc {
				return p.Tracks[a].Disc < p.Tracks[b].Disc
			}
			return p.Tracks[a].Number < p.Tracks[b].Number
		})
		discs := map[int]bool{}
		for _, t := range p.Tracks {
			discs[t.Disc] = true
		}
		p.Discs = max(1, len(discs))
	}
	return out
}

var coverName = regexp.MustCompile(`(?i)^(cover|folder|front|albumart|album)\b`)
var notCover = regexp.MustCompile(`(?i)(back|inlay|tray|disc|cd\d|booklet|inside|rear|matrix)`)
var scansDir = regexp.MustCompile(`(?i)^(scans?|artwork|covers?|art|images?)$`)

func pickCover(s *Scan, dir string) string {
	candidates := s.FilesIn(dir, isImage)
	for _, d := range s.Dirs() {
		if path.Dir(d) == dir && scansDir.MatchString(path.Base(d)) {
			candidates = append(candidates, s.FilesIn(d, isImage)...)
		}
	}
	for _, c := range candidates {
		if coverName.MatchString(path.Base(c)) {
			return c
		}
	}
	for _, c := range candidates {
		if !notCover.MatchString(path.Base(c)) {
			return c
		}
	}
	return ""
}

func trackNumber(v string) int {
	v, _, _ = strings.Cut(v, "/")
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return n
}

var yearPattern = regexp.MustCompile(`\b(1[89]\d\d|20\d\d)\b`)

func year(v string) string {
	return yearPattern.FindString(v)
}

func probeWarning(rel string, err error) string {
	return fmt.Sprintf("%s isn't playable audio, so it was left out (%v).", rel, err)
}
