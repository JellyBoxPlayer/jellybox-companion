package layout

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

const (
	DiscFolder = "folder"
	DiscCD     = "cd"
	DiscPrefix = "prefix"

	variousArtistsID = "89ad4ac3-39f7-470e-963a-56509c546377"

	SinglesFolder = "Singles"
)

func IsSingle(p intake.Preview) bool {
	return strings.EqualFold(p.ReleaseType, "single")
}

type Layout struct {
	Preset  string `json:"preset"`
	Folder  string `json:"folder"`
	File    string `json:"file"`
	Disc    string `json:"disc"`
	Various string `json:"various"`
}

type Preset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
	File   string `json:"file"`
}

var Presets = []Preset{
	{ID: "standard", Name: "Standard", Folder: "{albumartist}/{album}[ ({year})]", File: "{track} - {title}"},
	{ID: "year_first", Name: "Year first", Folder: "{albumartist}/[{year} - ]{album}", File: "{track} - {title}"},
	{ID: "by_type", Name: "Grouped by type", Folder: "{albumartist}/{releasetypes}/[{year} - ]{album}", File: "{track} - {title}"},
	{ID: "quality", Name: "With quality", Folder: "{albumartist}/[{year} - ]{album} \\[{quality}\\]", File: "{track} - {title}"},
	{ID: "flat", Name: "One folder per album", Folder: "{albumartist} - {album}[ ({year})]", File: "{track} - {title}"},
}

func Default() Layout {
	p := Presets[0]
	return Layout{Preset: p.ID, Folder: p.Folder, File: p.File, Disc: DiscFolder, Various: "Various Artists"}
}

type Field struct {
	Name    string `json:"name"`
	Level   string `json:"level"`
	Example string `json:"example"`
	Help    string `json:"help"`
}

var Fields = []Field{
	{"albumartist", "artist", "Nirvana", "Album artist"},
	{"albumartist_sort", "artist", "Beatles, The", "Album artist for sorting (from MusicBrainz, else the plain name)"},
	{"initial", "artist", "N", "First letter of the album artist"},
	{"album", "album", "Nevermind", "Album title"},
	{"year", "album", "1991", "Release year"},
	{"originalyear", "album", "1991", "Year of the first release, for reissues"},
	{"releasetype", "album", "Album", "Album, EP, Single, Live, Compilation…"},
	{"releasetypes", "album", "Albums", "The same, plural, for grouping folders"},
	{"edition", "album", "Deluxe Edition", "Edition name from MusicBrainz"},
	{"label", "album", "DGC", "Record label"},
	{"catalognumber", "album", "DGC-24425", "Catalogue number"},
	{"country", "album", "US", "Release country"},
	{"media", "album", "CD", "CD, Vinyl, Digital Media…"},
	{"format", "album", "FLAC", "FLAC, MP3, AAC…"},
	{"bitdepth", "album", "24", "Bit depth (lossless only)"},
	{"samplerate", "album", "96", "Sample rate in kHz"},
	{"quality", "album", "FLAC 24-96", "Format with bit depth and sample rate"},
	{"track", "track", "01", "Track number, padded"},
	{"disc", "track", "1", "Disc number"},
	{"title", "track", "Smells Like Teen Spirit", "Track title"},
	{"artist", "track", "Nirvana", "Track artist"},
	{"artist_if_different", "track", "", "Track artist, only when it differs from the album artist"},
}

func knownField(name string) bool {
	return slices.ContainsFunc(Fields, func(f Field) bool { return f.Name == name })
}

var (
	ErrNoAlbum      = errors.New("the folder template must contain {album}, so every album gets its own folder")
	ErrNoTrack      = errors.New("the file name template must contain {track} or {title}, so tracks don't overwrite each other")
	ErrSlashInFile  = errors.New("the file name template can't contain / or \\; put folders in the folder template")
	ErrTrackInPath  = errors.New("the folder template can't use track fields like {title} or {track}")
	ErrBadDisc      = errors.New("pick how discs are stored")
	ErrEmptyVarious = errors.New("give the folder for various-artists albums a name")
)

func (l Layout) Normalize() Layout {
	if p, ok := PresetByID(l.Preset); ok {
		l.Folder, l.File = p.Folder, p.File
	} else {
		l.Preset = "custom"
	}
	if l.Disc == "" {
		l.Disc = DiscFolder
	}
	l.Various = strings.TrimSpace(l.Various)
	if l.Various == "" {
		l.Various = "Various Artists"
	}
	return l
}

func PresetByID(id string) (Preset, bool) {
	i := slices.IndexFunc(Presets, func(p Preset) bool { return p.ID == id })
	if i < 0 {
		return Preset{}, false
	}
	return Presets[i], true
}

func (l Layout) Validate() error {
	folder, err := parse(l.Folder)
	if err != nil {
		return fmt.Errorf("folder: %w", err)
	}
	file, err := parse(l.File)
	if err != nil {
		return fmt.Errorf("file name: %w", err)
	}
	switch {
	case !uses(folder, "album"):
		return ErrNoAlbum
	case uses(folder, "track", "title", "disc", "artist", "artist_if_different"):
		return ErrTrackInPath
	case !uses(file, "track", "title"):
		return ErrNoTrack
	case hasText(file, `/\`):
		return ErrSlashInFile
	case l.Disc != DiscFolder && l.Disc != DiscCD && l.Disc != DiscPrefix:
		return ErrBadDisc
	case strings.TrimSpace(l.Various) == "":
		return ErrEmptyVarious
	}
	return nil
}

type Quality struct {
	Detail     string
	Format     string
	BitDepth   int
	SampleRate int
	Lossless   bool
}

func QualityOf(a intake.Album, s convert.Settings) Quality {
	if len(a.Sources) == 0 {
		return Quality{}
	}
	info := a.Sources[0].Info
	t := s.Normalize().For(info)
	if t.Codec.Lossless {
		return Quality{Format: t.Codec.Name, BitDepth: info.BitDepth, SampleRate: info.SampleRate, Lossless: true}
	}
	q := Quality{Format: t.Codec.Name, Detail: t.Label(), SampleRate: info.SampleRate}
	if t.Codec.ID == "vorbis" {
		q.Format = "OGG"
	}
	if t.Copy && info.Bitrate > 0 {
		q.Detail = strconv.Itoa(info.Bitrate / 1000)
	}
	return q
}

func (q Quality) label() string {
	switch {
	case q.Lossless && q.BitDepth > 0 && q.SampleRate > 0:
		return fmt.Sprintf("%s %d-%s", q.Format, q.BitDepth, kHz(q.SampleRate))
	case q.Detail != "":
		return q.Format + " " + q.Detail
	}
	return q.Format
}

func kHz(rate int) string {
	if rate == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(rate)/1000, 'f', -1, 64)
}

func isVarious(p intake.Preview) bool {
	return p.MBAlbumArtistID == variousArtistsID || strings.EqualFold(strings.TrimSpace(p.Artist), "various artists")
}

var noSlashes = strings.NewReplacer("/", "-", `\`, "-")

var plural = map[string]string{
	"album": "Albums", "ep": "EPs", "single": "Singles", "live": "Live", "compilation": "Compilations",
	"soundtrack": "Soundtracks", "remix": "Remixes", "demo": "Demos", "broadcast": "Broadcasts", "other": "Other",
}

func albumValues(l Layout, p intake.Preview, q Quality) map[string]string {
	artist := strings.TrimSpace(p.Artist)
	if artist == "" {
		artist = "Unknown Artist"
	}
	sortName := strings.TrimSpace(p.AlbumArtistSort)
	if sortName == "" {
		sortName = artist
	}
	if isVarious(p) {
		artist, sortName = l.Various, l.Various
	}
	album := strings.TrimSpace(p.Title)
	if album == "" {
		album = "Unknown Album"
	}
	rtype := strings.ToLower(p.ReleaseType)
	types := cmp.Or(plural[rtype], "Albums")
	displayType := ""
	switch rtype {
	case "":
	case "ep":
		displayType = "EP"
	default:
		displayType = strings.ToUpper(rtype[:1]) + rtype[1:]
	}
	bitdepth := ""
	if q.Lossless && q.BitDepth > 0 {
		bitdepth = strconv.Itoa(q.BitDepth)
	}
	original := ""
	if len(p.OriginalDate) >= 4 {
		original = p.OriginalDate[:4]
	}
	v := map[string]string{
		"albumartist": artist, "albumartist_sort": sortName, "initial": initial(sortName),
		"album": album, "year": p.Year, "originalyear": original,
		"releasetype": displayType, "releasetypes": types, "edition": p.Edition,
		"label": p.Label, "catalognumber": p.CatalogNumber, "country": p.Country, "media": p.Media,
		"format": q.Format, "bitdepth": bitdepth, "samplerate": kHz(q.SampleRate), "quality": q.label(),
	}
	for k, s := range v {
		v[k] = noSlashes.Replace(s)
	}
	return v
}

func initial(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if unicode.IsLetter(r) {
		return strings.ToUpper(string(r))
	}
	return "#"
}

func parseOr(template, fallback string) []node {
	nodes, err := parse(template)
	if err != nil {
		nodes, _ = parse(fallback)
	}
	return nodes
}

func AlbumPath(l Layout, p intake.Preview, q Quality) string {
	out, _ := render(parseOr(l.Folder, Default().Folder), albumValues(l, p, q))
	var parts []string
	for _, c := range strings.Split(out, "/") {
		if strings.TrimSpace(c) == "" {
			continue
		}
		parts = append(parts, SafeName(c, "Unknown"))
	}
	if len(parts) == 0 {
		return "Unknown Album"
	}
	if IsSingle(p) && !slices.Contains(parts[:len(parts)-1], SinglesFolder) {
		parts = slices.Insert(parts, len(parts)-1, SinglesFolder)
	}
	return path.Join(parts...)
}

func ArtistComponent(l Layout, p intake.Preview, q Quality, albumPath string) int {
	v := albumValues(l, p, q)
	parts := strings.Split(albumPath, "/")
	for i, c := range parts[:len(parts)-1] {
		if c == SafeName(v["albumartist"], "") || c == SafeName(v["albumartist_sort"], "") {
			return i
		}
	}
	return -1
}

func TrackPath(l Layout, p intake.Preview, q Quality, t intake.PreviewTrack, discs, maxNumber int, ext string) string {
	width := 2
	if maxNumber > 99 {
		width = 3
	}
	disc := max(t.Disc, 1)
	track := fmt.Sprintf("%0*d", width, t.Number)
	if discs > 1 && l.Disc == DiscPrefix {
		track = fmt.Sprintf("%d-%s", disc, track)
	}
	title := strings.TrimSpace(t.Title)
	if title == "" {
		title = fmt.Sprintf("Track %d", t.Number)
	}
	artist := strings.TrimSpace(t.Artist)
	if artist == "" {
		artist = p.Artist
	}
	different := ""
	if !strings.EqualFold(artist, strings.TrimSpace(p.Artist)) {
		different = artist
	}
	v := albumValues(l, p, q)
	v["track"], v["disc"], v["title"], v["artist"], v["artist_if_different"] = track, strconv.Itoa(disc), title, artist, different
	name, _ := render(parseOr(l.File, Default().File), v)
	name = SafeName(noSlashes.Replace(name), track) + ext
	if discs > 1 {
		switch l.Disc {
		case DiscFolder:
			return path.Join(fmt.Sprintf("Disc %d", disc), name)
		case DiscCD:
			return path.Join(fmt.Sprintf("CD%d", disc), name)
		}
	}
	return name
}
