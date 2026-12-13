package layout

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

var nevermind = intake.Preview{
	Artist: "Nirvana", Title: "Nevermind", Year: "1991", OriginalDate: "1991-09-24", ReleaseType: "album",
	Label: "DGC", Media: "CD", Edition: "Deluxe Edition",
}

var hires = Quality{Format: "FLAC", BitDepth: 24, SampleRate: 96000, Lossless: true}

func withPreset(id string) Layout {
	return Layout{Preset: id, Disc: DiscFolder}.Normalize()
}

func TestPresets(t *testing.T) {
	cases := map[string]string{
		"standard":   "Nirvana/Nevermind (1991)",
		"year_first": "Nirvana/1991 - Nevermind",
		"by_type":    "Nirvana/Albums/1991 - Nevermind",
		"quality":    "Nirvana/1991 - Nevermind [FLAC 24-96]",
		"flat":       "Nirvana - Nevermind (1991)",
	}
	for id, want := range cases {
		l := withPreset(id)
		if err := l.Validate(); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if got := AlbumPath(l, nevermind, hires); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}

func TestOptionalPartsAndSafety(t *testing.T) {
	l := Layout{Preset: "custom", Folder: "{initial}/{albumartist_sort}/{album}[ ({year})][ - {edition}]", File: "{track}[ - {artist_if_different}] - {title}", Disc: DiscPrefix}.Normalize()
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	p := intake.Preview{Artist: "AC/DC", AlbumArtistSort: "AC/DC", Title: "Back in Black: Live?"}
	if got := AlbumPath(l, p, Quality{}); got != "A/AC-DC/Back in Black - Live_" {
		t.Fatalf("got %q", got)
	}
	tr := intake.PreviewTrack{Disc: 2, Number: 3, Title: "Shoot to Thrill", Artist: "Guest"}
	if got := TrackPath(l, p, Quality{}, tr, 2, 10, ".flac"); got != "2-03 - Guest - Shoot to Thrill.flac" {
		t.Fatalf("track = %q", got)
	}
	tr.Artist = "ac/dc"
	if got := TrackPath(l, p, Quality{}, tr, 1, 10, ".flac"); got != "03 - Shoot to Thrill.flac" {
		t.Fatalf("track = %q", got)
	}
	va := intake.Preview{Artist: "Various Artists", Title: "Hits"}
	if got := AlbumPath(withPreset("standard"), va, Quality{}); got != "Various Artists/Hits" {
		t.Fatalf("va = %q", got)
	}
	l2 := withPreset("standard")
	l2.Various = "Compilations"
	if got := AlbumPath(l2, va, Quality{}); got != "Compilations/Hits" {
		t.Fatalf("va = %q", got)
	}
}

func TestDiscModes(t *testing.T) {
	tr := intake.PreviewTrack{Disc: 2, Number: 1, Title: "A"}
	for mode, want := range map[string]string{DiscFolder: "Disc 2/01 - A.flac", DiscCD: "CD2/01 - A.flac", DiscPrefix: "2-01 - A.flac"} {
		l := withPreset("standard")
		l.Disc = mode
		if got := TrackPath(l, nevermind, hires, tr, 2, 12, ".flac"); got != want {
			t.Errorf("%s = %q", mode, got)
		}
	}
	if got := TrackPath(withPreset("standard"), nevermind, hires, tr, 1, 12, ".flac"); got != "01 - A.flac" {
		t.Errorf("single disc = %q", got)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		folder, file string
		want         error
	}{
		{"{albumartist}", "{track} - {title}", ErrNoAlbum},
		{"{albumartist}/{album}/{title}", "{track}", ErrTrackInPath},
		{"{albumartist}/{album}", "{artist}", ErrNoTrack},
		{"{albumartist}/{album}", "x/{track}", ErrSlashInFile},
		{"{albumartist}/{album", "{track}", ErrSyntax},
		{"{albumartist}/{albm}", "{track}", ErrSyntax},
		{"{albumartist}/[{album}", "{track}", ErrSyntax},
		{"{albumartist}/{album}]", "{track}", ErrSyntax},
	}
	for _, c := range cases {
		err := Layout{Preset: "custom", Folder: c.folder, File: c.file}.Normalize().Validate()
		if !errors.Is(err, c.want) {
			t.Errorf("%q %q: err = %v, want %v", c.folder, c.file, err, c.want)
		}
	}
}

type tagProber map[string]string

func (p tagProber) Probe(_ context.Context, path string) (audio.Info, error) {
	return audio.Info{Tags: map[string]string{"musicbrainz_albumartistid": p[filepath.Base(filepath.Dir(path))]}}, nil
}

func TestResolveUsesExistingArtistFolder(t *testing.T) {
	lib := t.TempDir()
	mk := func(rel string) {
		os.MkdirAll(filepath.Join(lib, rel), 0o755)
		os.WriteFile(filepath.Join(lib, rel, "01.flac"), nil, 0o644)
	}
	mk("Beatles, The/Abbey Road")
	mk("Bjork/Homogenic")
	mk("Кино/Группа крови")

	cases := []struct {
		album, mbid, want, merged string
	}{
		{"The Beatles/Help! (1965)", "", "Beatles, The/Help! (1965)", "Beatles, The"},
		{"Björk/Post (1995)", "", "Bjork/Post (1995)", "Bjork"},
		{"Kino/Blood Type (1988)", "kino-id", "Кино/Blood Type (1988)", "Кино"},
		{"Kino/Blood Type (1988)", "", "Kino/Blood Type (1988)", ""},
		{"New Band/First (2020)", "", "New Band/First (2020)", ""},
	}
	for _, c := range cases {
		got := Resolve(context.Background(), lib, c.album, 0, c.mbid, tagProber{"Группа крови": "kino-id"})
		if got.Path != c.want || got.Merged != c.merged {
			t.Errorf("%s: got %+v, want %s / %s", c.album, got, c.want, c.merged)
		}
	}
}

func TestSafeName(t *testing.T) {
	cases := map[string]string{
		"AC/DC":                  "AC-DC",
		"Title: Sub":             "Title - Sub",
		"What?":                  "What_",
		"..hidden. ":             "hidden",
		"CON":                    "CON_",
		"  ":                     "fallback",
		"a\x00b":                 "a_b",
		strings.Repeat("я", 100): strings.Repeat("я", 60),
	}
	for in, want := range cases {
		if got := SafeName(in, "fallback"); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEachSingleGetsAFolderUnderSingles(t *testing.T) {
	single := intake.Preview{Artist: "Nirvana", Title: "Sliver", Year: "1990", ReleaseType: "single"}
	cases := map[string]string{
		"standard":   "Nirvana/Singles/Sliver (1990)",
		"year_first": "Nirvana/Singles/1990 - Sliver",
		"by_type":    "Nirvana/Singles/1990 - Sliver",
		"flat":       "Singles/Nirvana - Sliver (1990)",
	}
	for id, want := range cases {
		if got := AlbumPath(withPreset(id), single, hires); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}
