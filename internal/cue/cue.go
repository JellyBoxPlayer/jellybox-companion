package cue

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wlynxg/chardet"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
)

const FramesPerSecond = 75

type Frames int

func (f Frames) Seconds() float64 { return float64(f) / FramesPerSecond }

func (f Frames) Samples(rate int) int64 { return int64(f) * int64(rate) / FramesPerSecond }

func (f Frames) String() string {
	return fmt.Sprintf("%02d:%02d:%02d", int(f)/FramesPerSecond/60, int(f)/FramesPerSecond%60, int(f)%FramesPerSecond)
}

type Sheet struct {
	Encoding   string            `json:"encoding"`
	Performer  string            `json:"performer,omitempty"`
	Title      string            `json:"title,omitempty"`
	Songwriter string            `json:"songwriter,omitempty"`
	Catalog    string            `json:"catalog,omitempty"`
	Rem        map[string]string `json:"rem,omitempty"`
	Files      []File            `json:"files"`
}

type File struct {
	Name   string  `json:"name"`
	Type   string  `json:"type"`
	Tracks []Track `json:"tracks"`
}

type Track struct {
	Number     int               `json:"number"`
	Type       string            `json:"type"`
	Title      string            `json:"title,omitempty"`
	Performer  string            `json:"performer,omitempty"`
	Songwriter string            `json:"songwriter,omitempty"`
	ISRC       string            `json:"isrc,omitempty"`
	Flags      []string          `json:"flags,omitempty"`
	Pregap     Frames            `json:"pregap,omitempty"`
	Postgap    Frames            `json:"postgap,omitempty"`
	Indexes    map[int]Frames    `json:"indexes"`
	Rem        map[string]string `json:"rem,omitempty"`
}

func (t Track) Start() (Frames, bool) {
	f, ok := t.Indexes[1]
	return f, ok
}

func (s *Sheet) Tracks() []Track {
	var out []Track
	for _, f := range s.Files {
		out = append(out, f.Tracks...)
	}
	return out
}

func (s *Sheet) Date() string  { return s.Rem["DATE"] }
func (s *Sheet) Genre() string { return s.Rem["GENRE"] }

func Parse(raw []byte) (*Sheet, error) {
	return ParseWith(raw, "")
}

func ParseWith(raw []byte, encodingName string) (*Sheet, error) {
	text, enc, err := Decode(raw, encodingName)
	if err != nil {
		return nil, err
	}
	return parse(text, enc)
}

func Decode(raw []byte, forced string) (string, string, error) {
	switch {
	case bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}):
		return string(raw[3:]), "UTF-8", nil
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}):
		return decodeWith(unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM), raw, "UTF-16LE")
	case bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		return decodeWith(unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM), raw, "UTF-16BE")
	}
	if forced != "" {
		enc, err := htmlindex.Get(forced)
		if err != nil {
			return "", "", fmt.Errorf("unknown text encoding %q", forced)
		}
		name, _ := htmlindex.Name(enc)
		if name == "utf-8" {
			name = "UTF-8"
		}
		return decodeWith(enc, raw, name)
	}
	if utf8.Valid(raw) {
		return string(raw), "UTF-8", nil
	}
	name := chardet.Detect(raw).Charset
	if name == "" || strings.EqualFold(name, "ISO-8859-1") || strings.EqualFold(name, "ascii") {
		name = "windows-1252"
	}
	enc, err := htmlindex.Get(name)
	if err != nil {
		enc, _ = htmlindex.Get("windows-1252")
	}
	canonical, _ := htmlindex.Name(enc)
	return decodeWith(enc, raw, canonical)
}

func decodeWith(enc encoding.Encoding, raw []byte, name string) (string, string, error) {
	out, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return "", "", fmt.Errorf("decoding as %s: %w", name, err)
	}
	return strings.TrimPrefix(string(out), "\uFEFF"), name, nil
}

func parse(text, enc string) (*Sheet, error) {
	s := &Sheet{Encoding: enc, Rem: map[string]string{}}
	var file *File
	var track *Track

	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cmd, rest, _ := strings.Cut(line, " ")
		cmd = strings.ToUpper(cmd)
		rest = strings.TrimSpace(rest)
		lineErr := func(msg string) error { return fmt.Errorf("line %d: %s", n+1, msg) }

		switch cmd {
		case "REM":
			key, val, _ := strings.Cut(rest, " ")
			if key == "" {
				continue
			}
			rem := s.Rem
			if track != nil {
				if track.Rem == nil {
					track.Rem = map[string]string{}
				}
				rem = track.Rem
			}
			rem[strings.ToUpper(key)] = unquote(val)
		case "PERFORMER", "TITLE", "SONGWRITER":
			field := map[string]*string{"PERFORMER": &s.Performer, "TITLE": &s.Title, "SONGWRITER": &s.Songwriter}
			if track != nil {
				field = map[string]*string{"PERFORMER": &track.Performer, "TITLE": &track.Title, "SONGWRITER": &track.Songwriter}
			}
			*field[cmd] = unquote(rest)
		case "CATALOG":
			s.Catalog = unquote(rest)
		case "FILE":
			name, typ := splitFile(rest)
			if name == "" {
				return nil, lineErr("FILE without a name")
			}
			s.Files = append(s.Files, File{Name: name, Type: typ})
			file = &s.Files[len(s.Files)-1]
			track = nil
		case "TRACK":
			if file == nil {
				return nil, lineErr("TRACK before any FILE")
			}
			numStr, typ, _ := strings.Cut(rest, " ")
			num, ok := number(numStr)
			if !ok {
				return nil, lineErr(fmt.Sprintf("bad track number %q", numStr))
			}
			file.Tracks = append(file.Tracks, Track{Number: num, Type: strings.ToUpper(strings.TrimSpace(typ)), Indexes: map[int]Frames{}})
			track = &file.Tracks[len(file.Tracks)-1]
		case "INDEX":
			if track == nil {
				return nil, lineErr("INDEX outside a TRACK")
			}
			numStr, ts, _ := strings.Cut(rest, " ")
			num, ok := number(numStr)
			if !ok {
				return nil, lineErr(fmt.Sprintf("bad index number %q", numStr))
			}
			f, err := ParseTime(strings.TrimSpace(ts))
			if err != nil {
				return nil, lineErr(err.Error())
			}
			track.Indexes[num] = f
		case "PREGAP", "POSTGAP":
			if track == nil {
				return nil, lineErr(cmd + " outside a TRACK")
			}
			f, err := ParseTime(rest)
			if err != nil {
				return nil, lineErr(err.Error())
			}
			if cmd == "PREGAP" {
				track.Pregap = f
			} else {
				track.Postgap = f
			}
		case "ISRC":
			if track != nil {
				track.ISRC = unquote(rest)
			}
		case "FLAGS":
			if track != nil {
				track.Flags = strings.Fields(strings.ToUpper(rest))
			}
		}
	}

	tracks := s.Tracks()
	if len(tracks) == 0 {
		return nil, errors.New("the cue sheet has no tracks")
	}
	for _, t := range tracks {
		if _, ok := t.Start(); !ok {
			return nil, fmt.Errorf("track %d has no INDEX 01", t.Number)
		}
	}
	return s, nil
}

func number(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0 && n <= 99
}

func ParseTime(s string) (Frames, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("bad time %q", s)
	}
	var v [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("bad time %q", s)
		}
		v[i] = n
	}
	if v[1] > 59 || v[2] >= FramesPerSecond {
		return 0, fmt.Errorf("bad time %q", s)
	}
	return Frames((v[0]*60+v[1])*FramesPerSecond + v[2]), nil
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func splitFile(rest string) (name, typ string) {
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, `"`) {
		if end := strings.LastIndex(rest, `"`); end > 0 {
			return rest[1:end], strings.ToUpper(strings.TrimSpace(rest[end+1:]))
		}
	}
	if i := strings.LastIndex(rest, " "); i > 0 {
		return strings.TrimSpace(rest[:i]), strings.ToUpper(rest[i+1:])
	}
	return rest, ""
}
