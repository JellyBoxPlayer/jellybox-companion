package intake

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/cue"
)

type fakeProber map[string]audio.Info

func (f fakeProber) Probe(_ context.Context, p string) (audio.Info, error) {
	info, ok := f[filepath.Base(p)]
	if !ok {
		return audio.Info{}, audio.ErrNoAudio
	}
	return info, nil
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func flac(duration float64, tags map[string]string) audio.Info {
	return audio.Info{Codec: "flac", Lossless: true, Duration: duration, SampleRate: 44100, Channels: 2, BitDepth: 16, Tags: tags}
}

const kidACue = `PERFORMER "Radiohead"
TITLE "Kid A"
REM DATE 2000
FILE "Radiohead - Kid A.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Everything In Its Right Place"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Kid A"
    INDEX 01 04:11:20
`

func TestImageWithCue(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"Kid A/Radiohead - Kid A.cue":  kidACue,
		"Kid A/Radiohead - Kid A.flac": "audio",
		"Kid A/folder.jpg":             "img",
		"Kid A/back.jpg":               "img",
		"Kid A/rip.log":                "log",
		"Kid A/notes.nfo":              "nfo",
	})
	res, err := Analyze(context.Background(), root, fakeProber{"Radiohead - Kid A.flac": flac(540, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 {
		t.Fatalf("albums = %+v", res.Albums)
	}
	a := res.Albums[0]
	if a.Kind != KindCueImage || a.Cue != "Kid A/Radiohead - Kid A.cue" || a.Cover != "Kid A/folder.jpg" || a.Log != "Kid A/rip.log" {
		t.Fatalf("album = %+v", a)
	}
	p := a.Preview
	if p.Artist != "Radiohead" || p.Title != "Kid A" || p.Year != "2000" || len(p.Tracks) != 2 || p.Discs != 1 {
		t.Fatalf("preview = %+v", p)
	}
	if d := p.Tracks[0].Duration; d < 251.2 || d > 251.3 {
		t.Fatalf("track 1 duration = %f", d)
	}
	if d := p.Tracks[1].Duration; d < 288.7 || d > 288.8 {
		t.Fatalf("track 2 duration = %f", d)
	}
	if len(res.Ignored) != 1 || res.Ignored[0] != "Kid A/notes.nfo" {
		t.Fatalf("ignored = %v", res.Ignored)
	}
}

func TestCueWithWrongExtensionAndOtherName(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"a/CDImage.cue": strings.Replace(kidACue, "Radiohead - Kid A.wav", "C:\\rips\\image.wav", 1),
		"a/image.ape":   "audio",
	})
	res, err := Analyze(context.Background(), root, fakeProber{"image.ape": {Codec: "ape", Lossless: true, Duration: 540, SampleRate: 44100, Channels: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || res.Albums[0].Kind != KindCueImage || res.Albums[0].Sources[0].Path != "a/image.ape" {
		t.Fatalf("albums = %+v warnings = %v", res.Albums, res.Warnings)
	}
}

func TestCueMissingItsAudioFallsBackToTracks(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"x/album.cue": kidACue,
		"x/01.flac":   "a",
		"x/02.flac":   "a",
	})
	res, err := Analyze(context.Background(), root, fakeProber{
		"01.flac": flac(200, map[string]string{"title": "One", "track": "1/2", "album": "Thing", "artist": "Band"}),
		"02.flac": flac(210, map[string]string{"title": "Two", "track": "2/2", "album": "Thing", "artist": "Band"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || res.Albums[0].Kind != KindTracks || len(res.Albums[0].Sources) != 2 {
		t.Fatalf("albums = %+v", res.Albums)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "isn't in the upload") {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	if res.Albums[0].Preview.Title != "Thing" || res.Albums[0].Preview.Artist != "Band" {
		t.Fatalf("preview = %+v", res.Albums[0].Preview)
	}
}

func TestMultiDiscFolders(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"Album/CD1/01.flac": "a", "Album/CD1/02.flac": "a",
		"Album/CD 2/01.flac": "a",
		"Album/cover.png":    "img",
	})
	prober := fakeProber{"01.flac": flac(100, map[string]string{"album": "Big"}), "02.flac": flac(100, map[string]string{"album": "Big"})}
	res, err := Analyze(context.Background(), root, prober)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 {
		t.Fatalf("albums = %+v", res.Albums)
	}
	a := res.Albums[0]
	if a.Dir != "Album" || a.Preview.Discs != 2 || len(a.Preview.Tracks) != 3 || a.Cover != "Album/cover.png" {
		t.Fatalf("album = %+v", a)
	}
	if a.Preview.Tracks[2].Disc != 2 {
		t.Fatalf("tracks = %+v", a.Preview.Tracks)
	}
}

func TestEmbeddedCue(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"one.flac": "a"})
	res, err := Analyze(context.Background(), root, fakeProber{"one.flac": flac(540, map[string]string{"cuesheet": kidACue, "album": "Kid A"})})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || res.Albums[0].Kind != KindEmbeddedCue || len(res.Albums[0].Preview.Tracks) != 2 {
		t.Fatalf("albums = %+v", res.Albums)
	}
	if _, ok := res.Albums[0].Sources[0].Info.Tags["cuesheet"]; ok {
		t.Fatal("cuesheet tag should not be kept twice")
	}
}

func TestLongSingleFileWithoutCueWarns(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"x/image.flac": "a"})
	res, err := Analyze(context.Background(), root, fakeProber{"image.flac": flac(45*60, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 1 || len(res.Albums[0].Warnings) != 1 || !strings.Contains(res.Albums[0].Warnings[0], "no cue sheet") {
		t.Fatalf("albums = %+v", res.Albums)
	}
}

func TestUnplayableAudioIsReported(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"broken.mp3": "x"})
	res, err := Analyze(context.Background(), root, fakeProber{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 0 || len(res.Warnings) != 1 {
		t.Fatalf("result = %+v", res)
	}
}

func makeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

func TestUnpackZip(t *testing.T) {
	root := t.TempDir()
	makeZip(t, filepath.Join(root, "Band - Album.zip"), map[string]string{
		"Band - Album/01.flac":   "a",
		"../../evil.txt":         "nope",
		"__MACOSX/._01.flac":     "junk",
		"inner/nested.zip":       "",
		"Band - Album/cover.jpg": "img",
	})
	warnings, err := Unpack(context.Background(), root, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "Band - Album", "Band - Album", "01.flac")); err != nil {
		t.Fatalf("not unpacked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "Band - Album.zip")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("archive should be removed after unpacking")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "evil.txt")); err == nil {
		t.Fatal("zip slip entry was written outside the folder")
	}
	if _, err := os.Stat(filepath.Join(root, "Band - Album", "__MACOSX")); err == nil {
		t.Fatal("__MACOSX should be skipped")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "nested.zip") {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestUnpackLimits(t *testing.T) {
	root := t.TempDir()
	makeZip(t, filepath.Join(root, "big.zip"), map[string]string{"a.flac": strings.Repeat("x", 2048)})
	if _, err := Unpack(context.Background(), root, Limits{MaxBytes: 1024, MaxFiles: 10, MaxDepth: 3}); !errors.Is(err, ErrTooBig) {
		t.Fatalf("err = %v", err)
	}
}

func TestNaturalOrder(t *testing.T) {
	if !naturalLess("track 2.flac", "track 10.flac") || naturalLess("b", "A") {
		t.Fatal("natural order is wrong")
	}
}

func TestRealFilesEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "upload")
	os.MkdirAll(dir, 0o755)
	gen := func(name string, seconds string, meta ...string) {
		args := []string{"-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=" + seconds, "-ac", "2"}
		for _, m := range meta {
			args = append(args, "-metadata", m)
		}
		args = append(args, filepath.Join(dir, name))
		if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg: %v %s", err, out)
		}
	}
	gen("image.flac", "6")
	os.WriteFile(filepath.Join(dir, "image.cue"), []byte("PERFORMER \"Tone\"\nTITLE \"Sine\"\nFILE \"image.wav\" WAVE\nTRACK 01 AUDIO\nTITLE \"A\"\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nTITLE \"B\"\nINDEX 01 00:02:00\nTRACK 03 AUDIO\nTITLE \"C\"\nINDEX 01 00:04:00\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "loose"), 0o755)
	gen("loose/01 - one.mp3", "1", "title=One", "album=Loose", "artist=Someone", "track=1")

	res, err := Analyze(context.Background(), dir, audio.FFprobe{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Albums) != 2 {
		t.Fatalf("albums = %+v warnings = %v", res.Albums, res.Warnings)
	}
	img, loose := res.Albums[0], res.Albums[1]
	if img.Kind != KindCueImage || len(img.Preview.Tracks) != 3 || img.Preview.Tracks[2].Duration < 1.9 || img.Preview.Tracks[2].Duration > 2.1 {
		t.Fatalf("image album = %+v", img.Preview)
	}
	if loose.Kind != KindTracks || loose.Preview.Title != "Loose" || loose.Sources[0].Info.Lossless {
		t.Fatalf("loose album = %+v", loose)
	}
}

func TestReparseWithAnotherEncoding(t *testing.T) {
	root := t.TempDir()
	text := "PERFORMER \"Кино\"\nTITLE \"Группа крови\"\nFILE \"a.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"Группа крови\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"Закрой за мной дверь\"\n    INDEX 01 00:10:00\n"
	raw, _ := charmap.Windows1251.NewEncoder().Bytes([]byte(text))
	os.WriteFile(filepath.Join(root, "a.cue"), raw, 0o644)
	sheet, _ := cue.ParseWith(raw, "windows-1252")
	a := Album{Cue: "a.cue", Sheet: sheet, Preview: Preview{Artist: sheet.Performer, Title: sheet.Title, Tracks: []PreviewTrack{{Number: 1, Title: "x"}, {Number: 2, Title: "y"}}},
		Warnings: []string{encodingWarning("windows-1252"), "other"}}
	if err := Reparse(&a, root, "windows-1251"); err != nil {
		t.Fatal(err)
	}
	if a.Preview.Artist != "Кино" || a.Preview.Tracks[1].Title != "Закрой за мной дверь" || a.Sheet.Encoding != "windows-1251" {
		t.Fatalf("album = %+v", a.Preview)
	}
	if len(a.Warnings) != 1 || a.Warnings[0] != "other" {
		t.Fatalf("warnings = %v", a.Warnings)
	}
	if err := Reparse(&a, root, "no-such-thing"); err == nil {
		t.Fatal("unknown encoding accepted")
	}
}
