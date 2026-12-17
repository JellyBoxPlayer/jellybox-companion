package intake

import (
	"context"
	"strings"
	"testing"
)

func TestDiscMarkers(t *testing.T) {
	cases := []struct {
		name string
		n    int
		rest string
	}{
		{"CD1", 1, ""},
		{"Disc 2 - Bonus", 2, ""},
		{"cd_03", 3, ""},
		{"2025 (2026) - Death Above Life CD One", 1, "2025 (2026) - Death Above Life"},
		{"Death Above Life CD Two", 2, "Death Above Life"},
		{"Album (Disc 2)", 2, "Album"},
		{"Album [CD 10]", 10, "Album"},
		{"Album - Disk II", 2, "Album"},
		{"Album CD3", 3, "Album"},
	}
	for _, c := range cases {
		n, rest, ok := discMarker(c.name)
		if !ok || n != c.n || rest != c.rest {
			t.Errorf("discMarker(%q) = %d %q %v, want %d %q", c.name, n, rest, ok, c.n, c.rest)
		}
	}
	for _, name := range []string{"Discography", "CDs I Love", "Disco Inferno", "Album", "Scans", "Disciples", "Abacd 2x"} {
		if n, _, ok := discMarker(name); ok {
			t.Errorf("discMarker(%q) = %d, want none", name, n)
		}
	}
	if got := withoutDisc("Death Above Life CD One"); got != "Death Above Life" {
		t.Errorf("withoutDisc = %q", got)
	}
	if got := withoutDisc("Album - Disc 2"); got != "Album" {
		t.Errorf("withoutDisc = %q", got)
	}
}

func discCue(title, file string, tracks ...string) string {
	var b strings.Builder
	b.WriteString("PERFORMER \"Band\"\nTITLE \"" + title + "\"\nFILE \"" + file + "\" WAVE\n")
	for i, t := range tracks {
		b.WriteString("  TRACK 0" + string(rune('1'+i)) + " AUDIO\n    TITLE \"" + t + "\"\n    INDEX 01 0" + string(rune('0'+i)) + ":00:00\n")
	}
	return b.String()
}

func TestDiscFoldersNamedAtTheEndAreOneAlbum(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"Band/2025 - Record/2025 - Record CD One/Band - Record CD One.cue":  discCue("Record CD One", "Band - Record CD One.flac", "a", "b", "c"),
		"Band/2025 - Record/2025 - Record CD One/Band - Record CD One.flac": "audio",
		"Band/2025 - Record/2025 - Record CD Two/Band - Record CD Two.cue":  discCue("Record CD Two", "Band - Record CD Two.flac", "d", "e"),
		"Band/2025 - Record/2025 - Record CD Two/Band - Record CD Two.flac": "audio",
		"Band/2025 - Record/Scans/Front.jpg":                                "img",
	})
	res, err := Analyze(context.Background(), root, fakeProber{
		"Band - Record CD One.flac": flac(600, nil), "Band - Record CD Two.flac": flac(400, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 {
		t.Fatalf("albums = %d", len(res.Albums))
	}
	a := res.Albums[0]
	p := a.Preview
	if a.Dir != "Band/2025 - Record" || p.Title != "Record" || p.Discs != 2 || len(p.Tracks) != 5 || a.Cover != "Band/2025 - Record/Scans/Front.jpg" {
		t.Fatalf("album = dir %q title %q discs %d tracks %d cover %q", a.Dir, p.Title, p.Discs, len(p.Tracks), a.Cover)
	}
	if p.Tracks[0].Disc != 1 || p.Tracks[3].Disc != 2 || p.Tracks[3].Title != "d" {
		t.Fatalf("tracks = %+v", p.Tracks)
	}
}

func TestTwoAlbumsWithDiscFoldersStayApart(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"Band/One CD1/one.cue":  discCue("One", "one.flac", "a"),
		"Band/One CD1/one.flac": "audio",
		"Band/One CD2/two.cue":  discCue("One", "two.flac", "b"),
		"Band/One CD2/two.flac": "audio",
		"Band/Two CD1/x.cue":    discCue("Two", "x.flac", "c"),
		"Band/Two CD1/x.flac":   "audio",
	})
	res, err := Analyze(context.Background(), root, fakeProber{"one.flac": flac(300, nil), "two.flac": flac(300, nil), "x.flac": flac(300, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 2 {
		t.Fatalf("albums = %d", len(res.Albums))
	}
	if res.Albums[0].Preview.Discs != 2 || res.Albums[1].Preview.Discs != 1 {
		t.Fatalf("discs = %d, %d", res.Albums[0].Preview.Discs, res.Albums[1].Preview.Discs)
	}
}

func TestTwoCuesInOneFolderNamedByDisc(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"Record/Record CD1.cue":  discCue("Record (Disc 1)", "Record CD1.flac", "a", "b"),
		"Record/Record CD1.flac": "audio",
		"Record/Record CD2.cue":  discCue("Record (Disc 2)", "Record CD2.flac", "c", "d"),
		"Record/Record CD2.flac": "audio",
	})
	res, err := Analyze(context.Background(), root, fakeProber{"Record CD1.flac": flac(500, nil), "Record CD2.flac": flac(300, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || res.Albums[0].Preview.Title != "Record" || res.Albums[0].Preview.Discs != 2 {
		t.Fatalf("albums = %+v", res.Albums)
	}
}
