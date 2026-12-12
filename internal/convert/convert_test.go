package convert

import (
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

func TestLossless(t *testing.T) {
	keep := Default()
	if got := keep.For(audio.Info{Codec: "flac", Lossless: true}); got.Codec.ID != "flac" {
		t.Fatalf("flac kept as %s", got.Codec.ID)
	}
	if got := keep.For(audio.Info{Codec: "alac", Lossless: true}); got.Codec.ID != "alac" {
		t.Fatalf("alac kept as %s", got.Codec.ID)
	}
	if got := keep.For(audio.Info{Codec: "ape", Lossless: true}); got.Codec.ID != "flac" {
		t.Fatalf("ape kept as %s", got.Codec.ID)
	}
	s := Settings{Lossless: Rule{Codec: "alac"}}.Normalize()
	if got := s.For(audio.Info{Codec: "flac", Lossless: true}); got.Codec.ID != "alac" {
		t.Fatalf("flac -> %s", got.Codec.ID)
	}
	s = Settings{Lossless: Rule{Codec: "mp3", Quality: "v2"}}.Normalize()
	if got := s.For(audio.Info{Codec: "flac", Lossless: true}); got.Codec.ID != "mp3" || got.Quality.ID != "v2" {
		t.Fatalf("flac -> %+v", got)
	}
}

func TestLossyNeverGoesUp(t *testing.T) {
	cases := []struct {
		rule    Rule
		codec   string
		kbps    int
		copy    bool
		outKbps int
		outID   string
	}{
		{Rule{Codec: Keep}, "mp3", 320, true, 0, "mp3"},
		{Rule{Codec: "mp3", Quality: "256"}, "mp3", 128, true, 0, "mp3"},
		{Rule{Codec: "mp3", Quality: "256"}, "mp3", 260, true, 0, "mp3"},
		{Rule{Codec: "mp3", Quality: "192"}, "mp3", 320, false, 192, "mp3"},
		{Rule{Codec: "aac", Quality: "256"}, "mp3", 128, false, 128, "aac"},
		{Rule{Codec: "aac", Quality: "256"}, "mp3", 200, false, 192, "aac"},
		{Rule{Codec: "opus", Quality: "128"}, "aac", 320, false, 128, "opus"},
		{Rule{Codec: "aac", Quality: "256"}, "aac", 0, true, 0, "aac"},
	}
	for _, c := range cases {
		got := Settings{Lossy: c.rule}.Normalize().For(audio.Info{Codec: c.codec, Bitrate: c.kbps * 1000})
		if got.Copy != c.copy || got.Kbps != c.outKbps || got.Codec.ID != c.outID {
			t.Errorf("%+v from %s %d: got copy=%v kbps=%d codec=%s", c.rule, c.codec, c.kbps, got.Copy, got.Kbps, got.Codec.ID)
		}
	}
}

func TestValidate(t *testing.T) {
	bad := []Settings{
		{Lossless: Rule{Codec: "wma"}, Lossy: Rule{Codec: Keep}},
		{Lossless: Rule{Codec: Keep}, Lossy: Rule{Codec: "flac", Quality: "256"}},
		{Lossless: Rule{Codec: Keep}, Lossy: Rule{Codec: "opus", Quality: "320"}},
		{Lossless: Rule{Codec: Keep}, Lossy: Rule{Codec: "mp3", Quality: "200"}},
	}
	for _, s := range bad {
		if s.Normalize().Validate() == nil {
			t.Errorf("%+v accepted", s)
		}
	}
	if err := (Settings{Lossless: Rule{Codec: "flac"}, Lossy: Rule{Codec: "mp3", Quality: "192"}}).Normalize().Validate(); err != nil {
		t.Fatal(err)
	}
}
