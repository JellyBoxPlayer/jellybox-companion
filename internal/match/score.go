package match

import (
	"regexp"
	"strings"
	"unicode"

	mb "go.uploadedlobster.com/musicbrainzws2"
	"golang.org/x/text/unicode/norm"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

const (
	formatBonus = 2.0
	titlesBonus = 100.0
)

func score(res *Result, r mb.Release, a intake.Album) float64 {
	s := res.Drift
	if formatFits(r, a) {
		s -= formatBonus
	}
	if titlesMatch(a.Preview, *res.Preview) {
		s -= titlesBonus
	}
	return s
}

func promote(res *Result, a intake.Album) {
	if res != nil && res.Status == StatusCheck && res.Drift <= exactDrift && titlesMatch(a.Preview, *res.Preview) {
		res.Status = StatusExact
	}
}

func titlesMatch(ours, theirs intake.Preview) bool {
	n := 0
	for i, t := range ours.Tracks {
		if t.Number == 0 {
			continue
		}
		if i >= len(theirs.Tracks) || !sameTitle(t.Title, theirs.Tracks[i].Title) {
			return false
		}
		n++
	}
	return n > 0
}

var (
	extras   = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]`)
	featured = regexp.MustCompile(`\s+(feat\.?|ft\.?|featuring)\s.*$`)
)

func sameTitle(a, b string) bool {
	if x, y := plain(a, true), plain(b, true); x != "" && y != "" {
		return x == y
	}
	x, y := plain(a, false), plain(b, false)
	return x != "" && x == y
}

func plain(s string, strip bool) string {
	s = strings.ToLower(s)
	if strip {
		s = extras.ReplaceAllString(s, "")
		s = featured.ReplaceAllString(s, "")
	}
	s = strings.ReplaceAll(s, "&", "and")
	var out strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func formatFits(r mb.Release, a intake.Album) bool {
	want := wantedFormat(a)
	if want == "" {
		return false
	}
	media := audioMedia(r.Media)
	if len(media) == 0 {
		return false
	}
	for _, m := range media {
		f := strings.ToLower(m.Format)
		cd := strings.Contains(f, "cd")
		if want == "cd" && !cd || want == "digital" && f != "digital media" {
			return false
		}
	}
	return true
}

func wantedFormat(a intake.Album) string {
	if len(a.Sources) == 0 {
		return ""
	}
	cd := true
	for _, s := range a.Sources {
		i := s.Info
		if !i.Lossless {
			return "digital"
		}
		if i.SampleRate != 44100 || i.BitDepth > 16 {
			cd = false
		}
	}
	if cd {
		return "cd"
	}
	return "digital"
}
