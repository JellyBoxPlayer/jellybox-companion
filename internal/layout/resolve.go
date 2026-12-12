package layout

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

const maxArtistScan = 400

type Resolved struct {
	Path   string `json:"path"`
	Merged string `json:"merged,omitempty"`
}

func Resolve(ctx context.Context, library, albumPath string, artistIndex int, mbArtistID string, prober audio.Prober) Resolved {
	parts := strings.Split(albumPath, "/")
	dir := library
	merged := ""
	for i, want := range parts[:len(parts)-1] {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			artistID := ""
			if i == artistIndex {
				artistID = mbArtistID
			}
			found := existingDir(ctx, dir, want, artistID, prober)
			if found == "" {
				break
			}
			parts[i] = found
		}
		dir = filepath.Join(dir, parts[i])
		if i == artistIndex {
			merged = path.Join(parts[:i+1]...)
		}
	}
	return Resolved{Path: path.Join(parts...), Merged: merged}
}

func existingDir(ctx context.Context, dir, want, mbArtistID string, prober audio.Prober) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	if key := Normalize(want); key != "" {
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && Normalize(e.Name()) == key {
				return e.Name()
			}
		}
	}
	if mbArtistID != "" && prober != nil {
		return byArtistID(ctx, dir, entries, mbArtistID, prober)
	}
	return ""
}

func Normalize(s string) string {
	s = strings.ToLower(norm.NFKD.String(strings.TrimSpace(s)))
	s = strings.TrimPrefix(s, "the ")
	s = strings.TrimSuffix(s, ", the")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func byArtistID(ctx context.Context, dir string, entries []fs.DirEntry, id string, prober audio.Prober) string {
	checked := 0
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if checked >= maxArtistScan || ctx.Err() != nil {
			return ""
		}
		checked++
		file := FirstAudio(filepath.Join(dir, e.Name()), 3)
		if file == "" {
			continue
		}
		info, err := prober.Probe(ctx, file)
		if err == nil && strings.EqualFold(info.Tag("musicbrainz_albumartistid", "musicbrainz album artist id"), id) {
			return e.Name()
		}
	}
	return ""
}

func FirstAudio(dir string, depth int) string {
	found := ""
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || strings.Count(rel, string(filepath.Separator)) >= depth-1) {
				return filepath.SkipDir
			}
			return nil
		}
		if audio.IsAudioFile(d.Name()) {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
