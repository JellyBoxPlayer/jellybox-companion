package match

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	mb "go.uploadedlobster.com/musicbrainzws2"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/musicbrainz"
)

const (
	StatusExact = "exact"
	StatusCheck = "check"
	StatusNone  = "none"
	StatusError = "error"
)

const (
	exactDrift  = 3.0
	searchDrift = 7.0
)

type Release struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Date     string `json:"date,omitempty"`
	Country  string `json:"country,omitempty"`
	Label    string `json:"label,omitempty"`
	Format   string `json:"format,omitempty"`
	Barcode  string `json:"barcode,omitempty"`
	HasCover bool   `json:"has_cover,omitempty"`
	GroupID  string `json:"group_id,omitempty"`
}

type Result struct {
	Status  string          `json:"status"`
	Method  string          `json:"method,omitempty"`
	Message string          `json:"message,omitempty"`
	Release *Release        `json:"release,omitempty"`
	Preview *intake.Preview `json:"preview,omitempty"`
	Drift   float64         `json:"drift,omitempty"`
}

type Source interface {
	Release(ctx context.Context, id string) (mb.Release, error)
	DiscID(ctx context.Context, id, toc string) (mb.DiscID, error)
	SearchReleases(ctx context.Context, query string, limit int) ([]mb.Release, error)
}

type Strategy interface {
	Name() string
	Find(ctx context.Context, src Source, a intake.Album) (*Result, error)
}

var Strategies = []Strategy{TagsStrategy{}, DiscIDStrategy{}, BarcodeStrategy{}, SearchStrategy{}}

type Matcher struct {
	Source Source
}

func (m Matcher) Match(ctx context.Context, a intake.Album) Result {
	var lastErr error
	for _, s := range Strategies {
		res, err := s.Find(ctx, m.Source, a)
		if ctx.Err() != nil {
			return Result{Status: StatusError, Message: "Cancelled."}
		}
		if err != nil {
			if !notFound(err) {
				lastErr = err
			}
			continue
		}
		if res != nil {
			res.Method = s.Name()
			return *res
		}
	}
	if lastErr != nil {
		reason := strings.TrimSpace(lastErr.Error())
		if reason == "" {
			reason = "it didn't answer"
		}
		return Result{Status: StatusError, Message: "MusicBrainz could not be reached (" + reason + "). Your own tags will be used unless you look it up again."}
	}
	return Result{Status: StatusNone, Message: "Not found on MusicBrainz. The tags from your files will be used."}
}

var mbidPattern = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

var ErrNotARelease = errors.New("paste a MusicBrainz release link or id")

func (m Matcher) Manual(ctx context.Context, a intake.Album, input string) (Result, error) {
	id := mbidPattern.FindString(strings.ToLower(input))
	if id == "" || strings.Contains(input, "release-group") {
		return Result{}, ErrNotARelease
	}
	r, err := m.Source.Release(ctx, id)
	if err != nil {
		return Result{}, fmt.Errorf("MusicBrainz didn't return this release: %w", err)
	}
	res, err := applied(r, 0, a.Preview, StatusExact)
	if err != nil {
		return Result{}, err
	}
	res.Method = "manual"
	return *res, nil
}

func applied(r mb.Release, medium int, base intake.Preview, status string) (*Result, error) {
	p, drift, err := Apply(r, medium, base)
	if err != nil {
		return nil, err
	}
	return &Result{Status: status, Release: summary(r), Preview: &p, Drift: drift}, nil
}

func notFound(err error) bool {
	var ce *mb.ClientError
	return errors.As(err, &ce) && ce.StatusCode == 404
}

type TagsStrategy struct{}

func (TagsStrategy) Name() string { return "tags" }

func (TagsStrategy) Find(ctx context.Context, src Source, a intake.Album) (*Result, error) {
	id := ""
	for _, s := range a.Sources {
		if id = mbidPattern.FindString(strings.ToLower(s.Info.Tag("musicbrainz_albumid", "musicbrainz album id"))); id != "" {
			break
		}
	}
	if id == "" {
		return nil, nil
	}
	r, err := src.Release(ctx, id)
	if err != nil {
		return nil, err
	}
	res, _ := applied(r, 0, a.Preview, StatusExact)
	return res, nil
}

type DiscIDStrategy struct{}

func (DiscIDStrategy) Name() string { return "discid" }

func (DiscIDStrategy) Find(ctx context.Context, src Source, a intake.Album) (*Result, error) {
	toc, ok := TOCFor(a)
	if !ok {
		return nil, nil
	}
	discID := toc.ID()
	disc, err := src.DiscID(ctx, discID, toc.String())
	if notFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	status := StatusCheck
	if disc.ID != "" {
		status = StatusExact
	}
	var best *Result
	bestScore := 0.0
	for _, r := range disc.Releases {
		medium := mediumWithDisc(r, discID)
		if medium == 0 {
			medium = mediumWithTracks(r, len(toc.Offsets))
		}
		if medium == 0 {
			continue
		}
		res, err := applied(r, medium, a.Preview, status)
		if err != nil {
			continue
		}
		s := score(res, r, a)
		if a.Preview.Barcode != "" && string(r.Barcode) == a.Preview.Barcode {
			s -= 1000
		}
		if r.Status == "Official" {
			s--
		}
		if best == nil || s < bestScore {
			best, bestScore = res, s
		}
	}
	promote(best, a)
	return best, nil
}

type BarcodeStrategy struct{}

func (BarcodeStrategy) Name() string { return "barcode" }

func (BarcodeStrategy) Find(ctx context.Context, src Source, a intake.Album) (*Result, error) {
	code := strings.TrimSpace(a.Preview.Barcode)
	if len(code) < 8 || strings.Trim(code, "0123456789") != "" || strings.Trim(code, "0") == "" {
		return nil, nil
	}
	found, err := src.SearchReleases(ctx, "barcode:"+code, 10)
	if err != nil {
		return nil, err
	}
	return bestOf(ctx, src, a, found, 3, exactDrift, StatusExact)
}

type SearchStrategy struct{}

func (SearchStrategy) Name() string { return "search" }

func (SearchStrategy) Find(ctx context.Context, src Source, a intake.Album) (*Result, error) {
	title, artist := strings.TrimSpace(a.Preview.Title), strings.TrimSpace(a.Preview.Artist)
	if title == "" || artist == "" {
		return nil, nil
	}
	q := fmt.Sprintf(`release:"%s" AND artist:"%s" AND tracks:%d`, quote(title), quote(artist), countTracks(a.Preview))
	found, err := src.SearchReleases(ctx, q, 10)
	if err != nil {
		return nil, err
	}
	var good []mb.Release
	for _, r := range found {
		if r.Score >= 80 {
			good = append(good, r)
		}
	}
	return bestOf(ctx, src, a, good, 4, searchDrift, StatusCheck)
}

func bestOf(ctx context.Context, src Source, a intake.Album, found []mb.Release, lookups int, maxDrift float64, status string) (*Result, error) {
	var best *Result
	bestScore := 0.0
	for _, cand := range found[:min(lookups, len(found))] {
		r, err := src.Release(ctx, string(cand.ID))
		if err != nil {
			return nil, err
		}
		res, err := applied(r, 0, a.Preview, status)
		if err != nil || res.Drift > maxDrift {
			continue
		}
		if s := score(res, r, a); best == nil || s < bestScore {
			best, bestScore = res, s
		}
	}
	promote(best, a)
	return best, nil
}

func quote(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

func countTracks(p intake.Preview) int {
	n := 0
	for _, t := range p.Tracks {
		if t.Number > 0 {
			n++
		}
	}
	return n
}

func mediumWithDisc(r mb.Release, id string) int {
	for _, m := range r.Media {
		for _, d := range m.Discs {
			if d.ID == id {
				return m.Position
			}
		}
	}
	return 0
}

func mediumWithTracks(r mb.Release, n int) int {
	for _, m := range r.Media {
		if len(m.Tracks) == n {
			return m.Position
		}
	}
	return 0
}

func TOCFor(a intake.Album) (musicbrainz.TOC, bool) {
	if a.Sheet == nil {
		return musicbrainz.TOC{}, false
	}
	offset := 0
	var starts []int
	first := 0
	byPath := map[string]int{}
	for _, s := range a.Sources {
		if s.Info.SampleRate != 44100 || s.Info.Channels != 2 || !s.Info.Lossless || s.Info.Samples == 0 {
			return musicbrainz.TOC{}, false
		}
		byPath[s.Path] = offset
		offset += musicbrainz.SectorsFromSamples(s.Info.Samples)
	}
	discs := map[int]bool{}
	for _, t := range a.Preview.Tracks {
		discs[max(t.Disc, 1)] = true
		if t.Number == 0 {
			continue
		}
		base, ok := byPath[t.Source]
		if !ok {
			return musicbrainz.TOC{}, false
		}
		if first == 0 {
			first = t.Number
		}
		starts = append(starts, base+int(t.Start))
	}
	if len(discs) != 1 || len(starts) == 0 || len(starts) > 99 || !sort.IntsAreSorted(starts) {
		return musicbrainz.TOC{}, false
	}
	return musicbrainz.NewTOC(first, starts, offset), true
}
