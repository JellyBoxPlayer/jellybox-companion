package intake

import (
	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/cue"
)

const (
	KindCueImage    = "cue_image"
	KindEmbeddedCue = "embedded_cue"
	KindTracks      = "tracks"
)

type Album struct {
	Kind     string     `json:"kind"`
	Dir      string     `json:"dir"`
	Cue      string     `json:"cue,omitempty"`
	Sheet    *cue.Sheet `json:"sheet,omitempty"`
	Sources  []Source   `json:"sources"`
	Cover    string     `json:"cover,omitempty"`
	Log      string     `json:"log,omitempty"`
	Preview  Preview    `json:"preview"`
	Warnings []string   `json:"warnings"`
}

type Source struct {
	Path  string     `json:"path"`
	Disc  int        `json:"disc"`
	Sheet *cue.Sheet `json:"sheet,omitempty"`
	Info  audio.Info `json:"info"`
}

type Preview struct {
	Artist  string         `json:"artist"`
	Title   string         `json:"title"`
	Year    string         `json:"year,omitempty"`
	Date    string         `json:"date,omitempty"`
	Barcode string         `json:"barcode,omitempty"`
	Genre   string         `json:"genre,omitempty"`
	Discs   int            `json:"discs"`
	Tracks  []PreviewTrack `json:"tracks"`

	DiscTotal        int    `json:"disc_total,omitempty"`
	OriginalDate     string `json:"original_date,omitempty"`
	Label            string `json:"label,omitempty"`
	CatalogNumber    string `json:"catalog_number,omitempty"`
	Country          string `json:"country,omitempty"`
	ReleaseType      string `json:"release_type,omitempty"`
	AlbumArtistSort  string `json:"album_artist_sort,omitempty"`
	Edition          string `json:"edition,omitempty"`
	Media            string `json:"media,omitempty"`
	MBAlbumID        string `json:"mb_album_id,omitempty"`
	MBReleaseGroupID string `json:"mb_release_group_id,omitempty"`
	MBAlbumArtistID  string `json:"mb_album_artist_id,omitempty"`
}

type PreviewTrack struct {
	Disc     int        `json:"disc"`
	Number   int        `json:"number"`
	Title    string     `json:"title"`
	Artist   string     `json:"artist,omitempty"`
	Composer string     `json:"composer,omitempty"`
	ISRC     string     `json:"isrc,omitempty"`
	Duration float64    `json:"duration"`
	Source   string     `json:"source"`
	Cut      bool       `json:"cut,omitempty"`
	Start    cue.Frames `json:"start,omitempty"`
	End      cue.Frames `json:"end,omitempty"`

	MBTrackID     string `json:"mb_track_id,omitempty"`
	MBRecordingID string `json:"mb_recording_id,omitempty"`
	MBArtistID    string `json:"mb_artist_id,omitempty"`
}

type Result struct {
	Albums   []Album  `json:"albums"`
	Ignored  []string `json:"ignored"`
	Warnings []string `json:"warnings"`
}
