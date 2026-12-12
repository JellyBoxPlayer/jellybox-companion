package cue

import (
	"testing"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
)

const eac = `REM GENRE Rock
REM DATE 2000
REM DISCID 860B640B
REM COMMENT "ExactAudioCopy v1.6"
CATALOG 0724352775323
PERFORMER "Radiohead"
TITLE "Kid A"
FILE "Radiohead - Kid A.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Everything In Its Right Place"
    PERFORMER "Radiohead"
    ISRC GBAYE0000351
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Kid A"
    INDEX 00 04:09:30
    INDEX 01 04:11:20
  TRACK 03 AUDIO
    TITLE "The National Anthem"
    FLAGS DCP
    INDEX 01 08:56:05
`

func TestParseEAC(t *testing.T) {
	s, err := Parse([]byte(eac))
	if err != nil {
		t.Fatal(err)
	}
	if s.Encoding != "UTF-8" || s.Performer != "Radiohead" || s.Title != "Kid A" || s.Catalog != "0724352775323" {
		t.Fatalf("sheet = %+v", s)
	}
	if s.Date() != "2000" || s.Genre() != "Rock" || s.Rem["COMMENT"] != "ExactAudioCopy v1.6" {
		t.Fatalf("rem = %v", s.Rem)
	}
	if len(s.Files) != 1 || s.Files[0].Name != "Radiohead - Kid A.wav" || s.Files[0].Type != "WAVE" {
		t.Fatalf("files = %+v", s.Files)
	}
	tr := s.Tracks()
	if len(tr) != 3 || tr[0].ISRC != "GBAYE0000351" || tr[1].Title != "Kid A" || tr[2].Flags[0] != "DCP" {
		t.Fatalf("tracks = %+v", tr)
	}
	start, _ := tr[1].Start()
	if start != Frames((4*60+11)*75+20) || tr[1].Indexes[0] != Frames((4*60+9)*75+30) {
		t.Fatalf("track 2 indexes = %v", tr[1].Indexes)
	}
}

func TestUnquotedFileAndCRLF(t *testing.T) {
	s, err := Parse([]byte("FILE My Album.flac WAVE\r\n  TRACK 1 AUDIO\r\n    INDEX 01 00:00:00\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Files[0].Name != "My Album.flac" || s.Files[0].Tracks[0].Number != 1 {
		t.Fatalf("files = %+v", s.Files)
	}
}

func TestEncodings(t *testing.T) {
	cyr, _ := charmap.Windows1251.NewEncoder().String("PERFORMER \"Кино\"\nTITLE \"Группа крови\"\nFILE \"a.flac\" WAVE\nTRACK 01 AUDIO\nTITLE \"Группа крови\"\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nTITLE \"Закрой за мной дверь, я ухожу\"\nINDEX 01 04:45:00\n")
	s, err := Parse([]byte(cyr))
	if err != nil {
		t.Fatal(err)
	}
	if s.Performer != "Кино" || s.Encoding != "windows-1251" {
		t.Fatalf("got %q in %s", s.Performer, s.Encoding)
	}

	sjis, _ := japanese.ShiftJIS.NewEncoder().String("PERFORMER \"宇多田ヒカル\"\nTITLE \"ファースト・ラヴ\"\nFILE \"a.flac\" WAVE\nTRACK 01 AUDIO\nTITLE \"オートマティック\"\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nTITLE \"ファースト・ラヴ\"\nINDEX 01 05:00:00\n")
	s, err = Parse([]byte(sjis))
	if err != nil {
		t.Fatal(err)
	}
	if s.Performer != "宇多田ヒカル" {
		t.Fatalf("got %q in %s", s.Performer, s.Encoding)
	}

	s, err = ParseWith([]byte(cyr), "windows-1252")
	if err != nil || s.Performer == "Кино" {
		t.Fatalf("forced encoding ignored: %q %v", s.Performer, err)
	}

	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte("TITLE \"x\"\nFILE a.flac WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\n")...)
	if s, err := Parse(bom); err != nil || s.Title != "x" {
		t.Fatalf("bom: %+v %v", s, err)
	}
}

func TestBadSheets(t *testing.T) {
	for _, in := range []string{
		"",
		"TITLE x\n",
		"TRACK 01 AUDIO\nINDEX 01 00:00:00\n",
		"FILE a.wav WAVE\nTRACK 01 AUDIO\nINDEX 00 00:00:00\n",
		"FILE a.wav WAVE\nTRACK 01 AUDIO\nINDEX 01 00:61:00\n",
	} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("expected error for %q", in)
		}
	}
}

func TestFramesToSamples(t *testing.T) {
	f := Frames(75*60 + 1)
	if f.Samples(44100) != 44100*60+588 {
		t.Fatalf("samples = %d", f.Samples(44100))
	}
	if f.String() != "01:00:01" {
		t.Fatalf("string = %s", f)
	}
}
