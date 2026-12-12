package layout

import (
	"path"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

type Example struct {
	Label string   `json:"label"`
	Paths []string `json:"paths"`
}

type sample struct {
	label   string
	preview intake.Preview
	quality Quality
	ext     string
	tracks  []intake.PreviewTrack
}

var samples = []sample{
	{
		label: "A hi-res album",
		preview: intake.Preview{Artist: "Nirvana", AlbumArtistSort: "Nirvana", Title: "Nevermind", Year: "1991", OriginalDate: "1991",
			ReleaseType: "album", Label: "DGC", CatalogNumber: "DGC-24425", Country: "US", Media: "CD"},
		quality: Quality{Format: "FLAC", BitDepth: 24, SampleRate: 96000, Lossless: true},
		ext:     ".flac",
		tracks:  []intake.PreviewTrack{{Disc: 1, Number: 1, Title: "Smells Like Teen Spirit", Artist: "Nirvana"}},
	},
	{
		label: "A double album",
		preview: intake.Preview{Artist: "The Beatles", AlbumArtistSort: "Beatles, The", Title: "The Beatles", Year: "1968",
			ReleaseType: "album", Edition: "2018 remaster", Media: "CD"},
		quality: Quality{Format: "FLAC", BitDepth: 16, SampleRate: 44100, Lossless: true},
		ext:     ".flac",
		tracks:  []intake.PreviewTrack{{Disc: 2, Number: 1, Title: "Birthday", Artist: "The Beatles"}},
	},
	{
		label:   "A compilation",
		preview: intake.Preview{Artist: "Various Artists", Title: "Pure Grunge", Year: "1995", ReleaseType: "compilation"},
		quality: Quality{Format: "MP3", SampleRate: 44100},
		ext:     ".mp3",
		tracks:  []intake.PreviewTrack{{Disc: 1, Number: 3, Title: "Black Hole Sun", Artist: "Soundgarden"}},
	},
}

func Examples(l Layout) []Example {
	var out []Example
	for _, s := range samples {
		discs := 1
		for _, t := range s.tracks {
			discs = max(discs, t.Disc)
		}
		folder := AlbumPath(l, s.preview, s.quality)
		e := Example{Label: s.label}
		for _, t := range s.tracks {
			e.Paths = append(e.Paths, path.Join(folder, TrackPath(l, s.preview, s.quality, t, discs, 20, s.ext)))
		}
		out = append(out, e)
	}
	return out
}
