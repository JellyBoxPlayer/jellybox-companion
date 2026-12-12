package process

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"go.senan.xyz/taglib"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/place"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " not installed")
		}
	}
}

func run(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).Output()
	if err != nil {
		t.Fatalf("ffmpeg %v: %v", args, err)
	}
	return out
}

func pcm(t *testing.T, file, format string) []byte {
	t.Helper()
	return run(t, "-i", file, "-map", "0:a:0", "-c:a", "pcm_"+format, "-f", format, "-")
}

func analyse(t *testing.T, dir string) intake.Album {
	t.Helper()
	res, err := intake.Analyze(context.Background(), dir, audio.FFprobe{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 {
		t.Fatalf("albums = %+v", res)
	}
	return res.Albums[0]
}

const cueSheet = `PERFORMER "Test Artist"
TITLE "Test: Album"
REM DATE 1999
REM GENRE Rock
CATALOG 0123456789012
FILE "image.wav" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two / Three"
    PERFORMER "Guest"
    INDEX 00 00:01:50
    INDEX 01 00:02:00
  TRACK 03 AUDIO
    TITLE "Last?"
    INDEX 01 00:03:37
`

func TestSplitImageIsSampleExact(t *testing.T) {
	needFFmpeg(t)
	for _, depth := range []struct {
		codec, format string
		rate          string
	}{{"pcm_s16le", "s16le", "44100"}, {"pcm_s24le", "s24le", "96000"}} {
		t.Run(depth.format, func(t *testing.T) {
			dir := t.TempDir()
			in := filepath.Join(dir, "in")
			os.MkdirAll(in, 0o755)
			run(t, "-f", "lavfi", "-i", "anoisesrc=d=5:r="+depth.rate+":a=0.3", "-ac", "2", "-c:a", depth.codec, filepath.Join(in, "image.wav"))
			run(t, "-f", "lavfi", "-i", "color=c=red:s=64x64", "-frames:v", "1", filepath.Join(in, "folder.jpg"))
			os.WriteFile(filepath.Join(in, "album.cue"), []byte(cueSheet), 0o644)

			a := analyse(t, in)
			out := filepath.Join(dir, "out")
			var last float64
			res, err := Album(context.Background(), a, Options{InputDir: in, OutDir: out, Progress: func(p float64) { last = p }})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"01 - One.flac", "02 - Two - Three.flac", "03 - Last_.flac", "cover.jpg"}
			if strings.Join(res.Files, "|") != strings.Join(want, "|") {
				t.Fatalf("files = %v", res.Files)
			}
			if last != 1 {
				t.Fatalf("progress ended at %v", last)
			}

			var joined []byte
			for _, f := range want[:3] {
				joined = append(joined, pcm(t, filepath.Join(out, f), depth.format)...)
			}
			if !bytes.Equal(joined, pcm(t, filepath.Join(in, "image.wav"), depth.format)) {
				t.Fatal("tracks joined together differ from the image")
			}

			info, err := audio.FFprobe{}.Probe(context.Background(), filepath.Join(out, "02 - Two - Three.flac"))
			if err != nil {
				t.Fatal(err)
			}
			checks := map[string]string{"title": "Two / Three", "artist": "Guest", "album": "Test: Album", "album_artist": "Test Artist",
				"track": "2", "date": "1999", "genre": "Rock", "barcode": "0123456789012"}
			for k, v := range checks {
				if got := info.Tag(k, k+"number"); got != v {
					t.Errorf("tag %s = %q, want %q (all: %v)", k, got, v, info.Tags)
				}
			}
			if !info.HasCover {
				t.Error("cover not embedded")
			}
			wantSamples := map[string]int64{"44100": 2 * 44100, "96000": 2 * 96000}[depth.rate]
			first := pcm(t, filepath.Join(out, "01 - One.flac"), depth.format)
			frame := int64(2 * map[string]int{"s16le": 2, "s24le": 3}[depth.format])
			if got := int64(len(first)) / frame; got != wantSamples {
				t.Fatalf("track 1 has %d samples, want %d", got, wantSamples)
			}
		})
	}
}

func TestCueLongerThanImageFails(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	os.MkdirAll(in, 0o755)
	run(t, "-f", "lavfi", "-i", "anoisesrc=d=3:r=44100", "-ac", "2", "-c:a", "pcm_s16le", filepath.Join(in, "image.wav"))
	os.WriteFile(filepath.Join(in, "album.cue"), []byte(strings.Replace(cueSheet, "00:03:37", "00:09:00", 1)), 0o644)
	a := analyse(t, in)
	_, err := Album(context.Background(), a, Options{InputDir: in, OutDir: filepath.Join(dir, "out")})
	if err == nil || !strings.Contains(err.Error(), "different copy") {
		t.Fatalf("err = %v", err)
	}
}

func TestLooseTracksAndPlacement(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in", "Some Album")
	os.MkdirAll(in, 0o755)
	run(t, "-f", "lavfi", "-i", "sine=d=1", "-c:a", "flac", "-metadata", "title=Alpha", "-metadata", "artist=Band", "-metadata", "album=Some Album", "-metadata", "track=1", "-metadata", "date=2001", filepath.Join(in, "01.flac"))
	run(t, "-f", "lavfi", "-i", "sine=d=1", "-c:a", "alac", "-metadata", "title=Beta", "-metadata", "artist=Band", "-metadata", "album=Some Album", "-metadata", "track=2", filepath.Join(in, "02.m4a"))
	run(t, "-f", "lavfi", "-i", "sine=d=1", "-c:a", "libmp3lame", "-metadata", "title=Gamma", "-metadata", "artist=Band", "-metadata", "album=Some Album", "-metadata", "track=3", filepath.Join(in, "03.mp3"))

	a := analyse(t, filepath.Join(dir, "in"))
	out := filepath.Join(dir, "out")
	res, err := Album(context.Background(), a, Options{InputDir: filepath.Join(dir, "in"), OutDir: out})
	if err != nil {
		t.Fatal(err)
	}
	want := "01 - Alpha.flac|02 - Beta.m4a|03 - Gamma.mp3"
	if strings.Join(res.Files, "|") != want {
		t.Fatalf("files = %v", res.Files)
	}
	if !bytes.Equal(pcm(t, filepath.Join(out, "02 - Beta.m4a"), "s16le"), pcm(t, filepath.Join(in, "02.m4a"), "s16le")) {
		t.Fatal("keeping ALAC changed the audio")
	}

	lib := t.TempDir()
	os.MkdirAll(filepath.Join(lib, "Band", "Some Album (2001)"), 0o755)
	placed, err := place.Album(context.Background(), out, lib, layout.AlbumPath(layout.Default(), a.Preview, layout.QualityOf(a, convert.Default())), "job1-0", "")
	if err != nil {
		t.Fatal(err)
	}
	if placed.Path != "Band/Some Album (2001) (2)" || !placed.Renamed {
		t.Fatalf("placed = %+v", placed)
	}
	for _, f := range strings.Split(want, "|") {
		if _, err := os.Stat(filepath.Join(lib, placed.Path, f)); err != nil {
			t.Fatal(err)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(lib, place.StagingDir)); len(entries) != 2 {
		t.Fatalf("staging left behind: %v", entries)
	}
}

func TestOtherFormats(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	os.MkdirAll(in, 0o755)
	run(t, "-f", "lavfi", "-i", "anoisesrc=d=5:r=44100:a=0.3", "-ac", "2", "-c:a", "pcm_s16le", filepath.Join(in, "image.wav"))
	run(t, "-f", "lavfi", "-i", "color=c=red:s=64x64", "-frames:v", "1", filepath.Join(in, "folder.jpg"))
	os.WriteFile(filepath.Join(in, "album.cue"), []byte(cueSheet), 0o644)
	a := analyse(t, in)
	a.Preview.MBAlbumID = "11111111-2222-3333-4444-555555555555"

	for _, c := range []struct{ codec, quality, ext string }{
		{"alac", "default", ".m4a"}, {"mp3", "v0", ".mp3"}, {"aac", "256", ".m4a"}, {"opus", "160", ".opus"}, {"vorbis", "q6", ".ogg"},
	} {
		t.Run(c.codec, func(t *testing.T) {
			out := filepath.Join(dir, "out-"+c.codec)
			conv := convert.Settings{Lossless: convert.Rule{Codec: c.codec, Quality: c.quality}}
			res, err := Album(context.Background(), a, Options{InputDir: in, OutDir: out, Convert: conv})
			if err != nil {
				t.Fatal(err)
			}
			want := "01 - One" + c.ext
			if res.Files[0] != want {
				t.Fatalf("files = %v", res.Files)
			}
			file := filepath.Join(out, "02 - Two - Three"+c.ext)
			tags, err := taglib.ReadTags(file)
			if err != nil {
				t.Fatal(err)
			}
			if tags[taglib.Title][0] != "Two / Three" || tags[taglib.AlbumArtist][0] != "Test Artist" || tags[taglib.MusicBrainzAlbumID][0] != a.Preview.MBAlbumID {
				t.Fatalf("tags = %v", tags)
			}
			if !strings.HasPrefix(tags[taglib.TrackNumber][0], "2") {
				t.Fatalf("track number = %v", tags[taglib.TrackNumber])
			}
			img, err := taglib.ReadImage(file)
			if err != nil || len(img) == 0 {
				t.Fatalf("no cover embedded: %v", err)
			}
			if c.codec == "alac" {
				var joined []byte
				for _, f := range res.Files[:3] {
					joined = append(joined, pcm(t, filepath.Join(out, f), "s16le")...)
				}
				if !bytes.Equal(joined, pcm(t, filepath.Join(in, "image.wav"), "s16le")) {
					t.Fatal("ALAC tracks differ from the image")
				}
			}
		})
	}
}

func TestLossyRules(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in", "Lossy")
	os.MkdirAll(in, 0o755)
	run(t, "-f", "lavfi", "-i", "anoisesrc=d=3:r=44100", "-ac", "2", "-c:a", "libmp3lame", "-b:a", "128k", "-metadata", "title=Low", "-metadata", "track=1", filepath.Join(in, "01.mp3"))
	run(t, "-f", "lavfi", "-i", "anoisesrc=d=3:r=44100", "-ac", "2", "-c:a", "libmp3lame", "-b:a", "320k", "-metadata", "title=High", "-metadata", "track=2", filepath.Join(in, "02.mp3"))
	a := analyse(t, filepath.Join(dir, "in"))

	cases := []struct {
		rule  convert.Rule
		files string
		kbps  map[string][2]int
	}{
		{convert.Rule{Codec: "keep"}, "01 - Low.mp3|02 - High.mp3", nil},
		{convert.Rule{Codec: "mp3", Quality: "192"}, "01 - Low.mp3|02 - High.mp3", map[string][2]int{"01 - Low.mp3": {110, 140}, "02 - High.mp3": {180, 200}}},
		{convert.Rule{Codec: "aac", Quality: "256"}, "01 - Low.m4a|02 - High.m4a", map[string][2]int{"01 - Low.m4a": {100, 145}, "02 - High.m4a": {220, 270}}},
	}
	for _, c := range cases {
		out := filepath.Join(dir, "out-"+c.rule.Codec+c.rule.Quality)
		res, err := Album(context.Background(), a, Options{InputDir: filepath.Join(dir, "in"), OutDir: out, Convert: convert.Settings{Lossy: c.rule}})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(res.Files, "|") != c.files {
			t.Fatalf("%v: files = %v", c.rule, res.Files)
		}
		for f, r := range c.kbps {
			info, err := audio.FFprobe{}.Probe(context.Background(), filepath.Join(out, f))
			if err != nil {
				t.Fatal(err)
			}
			if k := info.Bitrate / 1000; k < r[0] || k > r[1] {
				t.Errorf("%v: %s is %d kbps, want %d-%d", c.rule, f, k, r[0], r[1])
			}
			if tags, _ := taglib.ReadTags(filepath.Join(out, f)); len(tags[taglib.Title]) == 0 {
				t.Errorf("%s has no title", f)
			}
		}
	}
	keep, _ := os.ReadFile(filepath.Join(dir, "out-keep", "01 - Low.mp3"))
	orig, _ := os.ReadFile(filepath.Join(in, "01.mp3"))
	if len(keep) < len(orig)*9/10 {
		t.Fatal("kept MP3 looks re-encoded")
	}
}
