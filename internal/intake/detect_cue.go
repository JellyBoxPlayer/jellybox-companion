package intake

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/cue"
)

type CueImageDetector struct{}

func (CueImageDetector) Detect(s *Scan) ([]Album, []string) {
	var albums []Album
	var warnings []string
	for _, dir := range s.Dirs() {
		for _, cuePath := range s.FilesIn(dir, isCue) {
			raw, err := s.ReadFile(cuePath)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s could not be read: %v", cuePath, err))
				continue
			}
			sheet, err := cue.Parse(raw)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s is not a usable cue sheet: %v", cuePath, err))
				continue
			}
			files, missing := resolveCueFiles(s, dir, cuePath, sheet)
			if len(missing) > 0 {
				warnings = append(warnings, fmt.Sprintf("%s refers to %s, which isn't in the upload.", cuePath, strings.Join(missing, ", ")))
				continue
			}
			album, warn := cueAlbum(s, dir, cuePath, sheet, files)
			warnings = append(warnings, warn...)
			if album == nil {
				continue
			}
			s.Claim(cuePath)
			s.Claim(files...)
			albums = append(albums, *album)
		}
	}
	return albums, warnings
}

func resolveCueFiles(s *Scan, dir, cuePath string, sheet *cue.Sheet) (found, missing []string) {
	audioFiles := s.FilesIn(dir, isAudio)
	used := map[string]bool{}
	for _, f := range sheet.Files {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		unused := func(same func(a string) bool) string {
			for _, a := range audioFiles {
				if !used[a] && same(a) {
					return a
				}
			}
			return ""
		}
		match := unused(func(a string) bool { return strings.EqualFold(path.Base(a), name) })
		if match == "" {
			match = unused(func(a string) bool { return strings.EqualFold(stem(a), stem(name)) })
		}
		if match == "" && len(sheet.Files) == 1 {
			match = unused(func(a string) bool { return strings.EqualFold(stem(a), stem(cuePath)) })
			if match == "" && len(audioFiles) == 1 {
				match = audioFiles[0]
			}
		}
		if match == "" {
			missing = append(missing, name)
			continue
		}
		used[match] = true
		found = append(found, match)
	}
	return found, missing
}

func cueAlbum(s *Scan, dir, cuePath string, sheet *cue.Sheet, files []string) (*Album, []string) {
	var warnings []string
	kind := KindTracks
	for _, f := range sheet.Files {
		if len(f.Tracks) > 1 {
			kind = KindCueImage
		}
	}
	a := &Album{Kind: kind, Dir: dir, Cue: cuePath, Sheet: sheet}
	disc, _ := strconv.Atoi(sheet.Rem["DISCNUMBER"])
	for i, f := range files {
		info, err := s.Probe(f)
		if err != nil {
			warnings = append(warnings, probeWarning(f, err))
			return nil, warnings
		}
		delete(info.Tags, "cuesheet")
		a.Sources = append(a.Sources, Source{Path: f, Disc: disc, Info: info})
		a.Preview.Tracks = append(a.Preview.Tracks, sheetTracks(sheet, sheet.Files[i], f, info.Duration, disc, i == 0)...)
	}
	a.Preview.Artist = sheet.Performer
	a.Preview.Title = sheet.Title
	a.Preview.Year = year(sheet.Date())
	a.Preview.Date = sheet.Date()
	a.Preview.Genre = sheet.Genre()
	a.Preview.Barcode = sheet.Catalog
	if sheet.Encoding != "UTF-8" {
		a.Warnings = append(a.Warnings, encodingWarning(sheet.Encoding))
	}
	return a, warnings
}

const hiddenTrackMin = 2 * cue.FramesPerSecond

func sheetTracks(sheet *cue.Sheet, f cue.File, source string, duration float64, disc int, first bool) []PreviewTrack {
	var out []PreviewTrack
	cut := len(f.Tracks) > 1
	for i, t := range f.Tracks {
		start, _ := t.Start()
		if start > 0 {
			cut = true
		}
		var endFrames cue.Frames
		end := duration
		if i+1 < len(f.Tracks) {
			endFrames, _ = f.Tracks[i+1].Start()
			end = endFrames.Seconds()
		}
		if i == 0 && first && start >= hiddenTrackMin {
			out = append(out, PreviewTrack{
				Disc: disc, Number: 0, Title: "Hidden track", Artist: sheet.Performer,
				Duration: start.Seconds(), Source: source, Cut: true, End: start,
			})
		}
		artist := t.Performer
		if artist == "" {
			artist = sheet.Performer
		}
		out = append(out, PreviewTrack{
			Disc: disc, Number: t.Number, Title: t.Title, Artist: artist, Composer: t.Songwriter, ISRC: t.ISRC,
			Duration: max(0, end-start.Seconds()), Source: source, Start: start, End: endFrames,
		})
	}
	for i := range out {
		out[i].Cut = cut
	}
	return out
}

type EmbeddedCueDetector struct{}

func (EmbeddedCueDetector) Detect(s *Scan) ([]Album, []string) {
	var albums []Album
	for _, dir := range s.Dirs() {
		for _, f := range s.FilesIn(dir, isAudio) {
			info, err := s.Probe(f)
			if err != nil {
				continue
			}
			raw := info.Tag("cuesheet")
			if raw == "" {
				continue
			}
			sheet, err := cue.Parse([]byte(raw))
			if err != nil || len(sheet.Tracks()) < 2 {
				continue
			}
			delete(info.Tags, "cuesheet")
			a := Album{Kind: KindEmbeddedCue, Dir: dir, Sheet: sheet}
			a.Sources = []Source{{Path: f, Info: info}}
			for i, file := range sheet.Files {
				tracks := sheetTracks(sheet, file, f, info.Duration, 0, i == 0)
				for j := range tracks {
					tracks[j].Cut = true
				}
				a.Preview.Tracks = append(a.Preview.Tracks, tracks...)
			}
			a.Preview.Artist = firstNonEmpty(sheet.Performer, info.Tag("albumartist", "album_artist", "artist"))
			a.Preview.Title = firstNonEmpty(sheet.Title, info.Tag("album"))
			a.Preview.Date = firstNonEmpty(sheet.Date(), info.Tag("date", "year"))
			a.Preview.Year = year(a.Preview.Date)
			a.Preview.Barcode = firstNonEmpty(sheet.Catalog, info.Tag("barcode", "upc", "catalog"))
			a.Preview.Genre = firstNonEmpty(sheet.Genre(), info.Tag("genre"))
			s.Claim(f)
			albums = append(albums, a)
		}
	}
	return albums, nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
