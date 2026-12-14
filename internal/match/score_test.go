package match

import (
	"context"
	"testing"

	mb "go.uploadedlobster.com/musicbrainzws2"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

func searchAlbum(info audio.Info, titles ...string) intake.Album {
	lengths := []float64{100, 200, 50}
	var tracks []intake.PreviewTrack
	for i, t := range titles {
		tracks = append(tracks, intake.PreviewTrack{Number: i + 1, Title: t, Duration: lengths[i]})
	}
	return intake.Album{
		Kind:    intake.KindTracks,
		Sources: []intake.Source{{Path: "a", Info: info}},
		Preview: intake.Preview{Artist: "Real Band", Title: "Real Album", Tracks: tracks},
	}
}

var (
	cdFLAC = audio.Info{Codec: "flac", Lossless: true, SampleRate: 44100, BitDepth: 16, Channels: 2}
	mp3    = audio.Info{Codec: "mp3", SampleRate: 44100, Channels: 2}
)

func withFormat(r mb.Release, format string) mb.Release {
	r.Media[0].Format = format
	return r
}

func TestSearchWithSameTitlesIsExact(t *testing.T) {
	r := release("rel", 101, 200, 50)
	src := &fakeSource{releases: map[string]mb.Release{"rel": r}, search: []mb.Release{r}}

	res := Matcher{Source: src}.Match(context.Background(), searchAlbum(cdFLAC, "Real A", "real b (Remastered 2011)", "Réal C feat. Someone"))
	if res.Status != StatusExact || res.Method != "search" {
		t.Fatalf("same titles: %+v", res)
	}

	res = Matcher{Source: src}.Match(context.Background(), searchAlbum(cdFLAC, "Real A", "Something else", "Real C"))
	if res.Status != StatusCheck {
		t.Fatalf("one title differs: %+v", res)
	}

	loose := release("rel", 105, 200, 50)
	src.releases["rel"], src.search = loose, []mb.Release{loose}
	res = Matcher{Source: src}.Match(context.Background(), searchAlbum(cdFLAC, "Real A", "Real B", "Real C"))
	if res.Status != StatusCheck {
		t.Fatalf("same titles but a track 5 s off: %+v", res)
	}
}

func TestSearchPrefersTheFormatOfTheFiles(t *testing.T) {
	cd := withFormat(release("cd", 100, 200, 50), "CD")
	digital := withFormat(release("digital", 101, 201, 51), "Digital Media")
	src := &fakeSource{releases: map[string]mb.Release{"cd": cd, "digital": digital}, search: []mb.Release{cd, digital}}

	if res := (Matcher{Source: src}).Match(context.Background(), searchAlbum(mp3, "x", "y", "z")); res.Release.ID != "digital" {
		t.Fatalf("mp3 got %s", res.Release.ID)
	}
	src.search = []mb.Release{digital, cd}
	if res := (Matcher{Source: src}).Match(context.Background(), searchAlbum(cdFLAC, "x", "y", "z")); res.Release.ID != "cd" {
		t.Fatalf("CD-quality flac got %s", res.Release.ID)
	}

	far := withFormat(release("digital", 106, 200, 50), "Digital Media")
	src.releases["digital"] = far
	if res := (Matcher{Source: src}).Match(context.Background(), searchAlbum(mp3, "x", "y", "z")); res.Release.ID != "cd" {
		t.Fatalf("format should not beat a much closer length: got %s", res.Release.ID)
	}
}

func TestMatchingTitlesBeatFormat(t *testing.T) {
	cd := withFormat(release("cd", 100, 200, 50), "CD")
	other := withFormat(release("other", 100, 200, 50), "Digital Media")
	for i := range other.Media[0].Tracks {
		other.Media[0].Tracks[i].Title = "Different"
	}
	src := &fakeSource{releases: map[string]mb.Release{"cd": cd, "other": other}, search: []mb.Release{other, cd}}
	res := Matcher{Source: src}.Match(context.Background(), searchAlbum(mp3, "Real A", "Real B", "Real C"))
	if res.Release.ID != "cd" || res.Status != StatusExact {
		t.Fatalf("got %+v", res)
	}
}

func TestSameTitle(t *testing.T) {
	same := [][2]string{
		{"Don't Stop Me Now", "Don’t Stop Me Now"},
		{"Rock & Roll", "Rock and Roll"},
		{"Song (2011 Remaster)", "Song"},
		{"Song [Live]", "song"},
		{"Song ft. Guest", "Song"},
		{"Café", "Cafe"},
		{"(Untitled)", "(untitled)"},
	}
	for _, c := range same {
		if !sameTitle(c[0], c[1]) {
			t.Errorf("%q and %q should match", c[0], c[1])
		}
	}
	for _, c := range [][2]string{{"Song", "Other Song"}, {"Track 01", "Intro"}, {"", ""}} {
		if sameTitle(c[0], c[1]) {
			t.Errorf("%q and %q should not match", c[0], c[1])
		}
	}
}
