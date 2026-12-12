package intake

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

const longSingleFile = 20 * 60

type TracksDetector struct{}

func (TracksDetector) Detect(s *Scan) ([]Album, []string) {
	var albums []Album
	var warnings []string
	for _, dir := range s.Dirs() {
		files := s.FilesIn(dir, isAudio)
		if len(files) == 0 {
			continue
		}
		a := Album{Kind: KindTracks, Dir: dir}
		var artists, albumArtists, titles, years, dates, genres, barcodes []string
		for i, f := range files {
			info, err := s.Probe(f)
			if err != nil {
				warnings = append(warnings, probeWarning(f, err))
				s.Claim(f)
				continue
			}
			discTag, _, _ := strings.Cut(info.Tag("disc", "discnumber"), "/")
			disc, _ := strconv.Atoi(discTag)
			number := trackNumber(info.Tag("track", "tracknumber"))
			if number == 0 {
				number = i + 1
			}
			title := info.Tag("title")
			if title == "" {
				title = stem(f)
			}
			a.Sources = append(a.Sources, Source{Path: f, Disc: disc, Info: info})
			a.Preview.Tracks = append(a.Preview.Tracks, PreviewTrack{
				Disc: disc, Number: number, Title: title, Artist: info.Tag("artist"), Composer: info.Tag("composer"),
				ISRC: info.Tag("isrc", "tsrc"), Duration: info.Duration, Source: f,
			})
			artists = append(artists, info.Tag("artist"))
			albumArtists = append(albumArtists, info.Tag("albumartist", "album_artist", "album artist"))
			titles = append(titles, info.Tag("album"))
			years = append(years, year(info.Tag("date", "year", "originaldate")))
			dates = append(dates, info.Tag("date", "year", "originaldate"))
			barcodes = append(barcodes, info.Tag("barcode", "upc"))
			genres = append(genres, info.Tag("genre"))
			s.Claim(f)
		}
		if len(a.Sources) == 0 {
			continue
		}
		a.Preview.Artist = firstNonEmpty(mostCommon(albumArtists), mostCommon(artists))
		a.Preview.Title = firstNonEmpty(mostCommon(titles), path.Base(dir))
		if a.Preview.Title == "." {
			a.Preview.Title = ""
		}
		a.Preview.Year = mostCommon(years)
		a.Preview.Date = mostCommon(dates)
		a.Preview.Barcode = mostCommon(barcodes)
		a.Preview.Genre = mostCommon(genres)
		if len(a.Sources) == 1 && a.Sources[0].Info.Duration > longSingleFile {
			a.Warnings = append(a.Warnings, fmt.Sprintf(
				"%s is %d minutes long and looks like a whole album in one file, but there's no cue sheet to split it. Add the .cue file to split it into tracks.",
				path.Base(a.Sources[0].Path), int(a.Sources[0].Info.Duration/60)))
		}
		albums = append(albums, a)
	}
	return albums, warnings
}

func mostCommon(values []string) string {
	counts := map[string]int{}
	best, bestN := "", 0
	for _, v := range values {
		if v == "" {
			continue
		}
		counts[v]++
		if counts[v] > bestN {
			best, bestN = v, counts[v]
		}
	}
	return best
}
