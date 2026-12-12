package convert

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

const Keep = "keep"

type Rule struct {
	Codec   string `json:"codec"`
	Quality string `json:"quality,omitempty"`
}

type Settings struct {
	Lossless Rule `json:"lossless"`
	Lossy    Rule `json:"lossy"`
}

type Quality struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Short string   `json:"short,omitempty"`
	Args  []string `json:"-"`
}

type Codec struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Ext       string    `json:"ext"`
	Lossless  bool      `json:"lossless"`
	Encoder   string    `json:"-"`
	Default   string    `json:"default"`
	Qualities []Quality `json:"qualities"`
	MaxKbps   int       `json:"max_kbps,omitempty"`
}

var Codecs = []Codec{
	{
		ID: "flac", Name: "FLAC", Ext: ".flac", Lossless: true, Encoder: "flac", Default: "5",
		Qualities: []Quality{
			{ID: "5", Label: "Standard", Args: []string{"-compression_level", "5"}},
			{ID: "8", Label: "Smallest", Args: []string{"-compression_level", "8"}},
			{ID: "0", Label: "Fastest", Args: []string{"-compression_level", "0"}},
		},
	},
	{
		ID: "alac", Name: "ALAC", Ext: ".m4a", Lossless: true, Encoder: "alac", Default: "default",
		Qualities: []Quality{{ID: "default", Label: "Lossless"}},
	},
	{
		ID: "mp3", Name: "MP3", Ext: ".mp3", Encoder: "libmp3lame", Default: "v0", MaxKbps: 320,
		Qualities: []Quality{
			{ID: "v0", Label: "V0 (~245 kbps)", Short: "V0", Args: []string{"-q:a", "0"}},
			{ID: "v2", Label: "V2 (~190 kbps)", Short: "V2", Args: []string{"-q:a", "2"}},
			{ID: "320", Label: "320 kbps", Short: "320", Args: []string{"-b:a", "320k"}},
			{ID: "256", Label: "256 kbps", Short: "256", Args: []string{"-b:a", "256k"}},
			{ID: "192", Label: "192 kbps", Short: "192", Args: []string{"-b:a", "192k"}},
			{ID: "128", Label: "128 kbps", Short: "128", Args: []string{"-b:a", "128k"}},
		},
	},
	{
		ID: "aac", Name: "AAC", Ext: ".m4a", Encoder: "aac", Default: "256", MaxKbps: 320,
		Qualities: []Quality{
			{ID: "320", Label: "320 kbps", Short: "320", Args: []string{"-b:a", "320k"}},
			{ID: "256", Label: "256 kbps", Short: "256", Args: []string{"-b:a", "256k"}},
			{ID: "192", Label: "192 kbps", Short: "192", Args: []string{"-b:a", "192k"}},
			{ID: "128", Label: "128 kbps", Short: "128", Args: []string{"-b:a", "128k"}},
		},
	},
	{
		ID: "opus", Name: "Opus", Ext: ".opus", Encoder: "libopus", Default: "160", MaxKbps: 256,
		Qualities: []Quality{
			{ID: "256", Label: "256 kbps", Short: "256", Args: []string{"-b:a", "256k"}},
			{ID: "192", Label: "192 kbps", Short: "192", Args: []string{"-b:a", "192k"}},
			{ID: "160", Label: "160 kbps", Short: "160", Args: []string{"-b:a", "160k"}},
			{ID: "128", Label: "128 kbps", Short: "128", Args: []string{"-b:a", "128k"}},
			{ID: "96", Label: "96 kbps", Short: "96", Args: []string{"-b:a", "96k"}},
		},
	},
	{
		ID: "vorbis", Name: "Ogg Vorbis", Ext: ".ogg", Encoder: "libvorbis", Default: "q6", MaxKbps: 320,
		Qualities: []Quality{
			{ID: "q8", Label: "q8 (~256 kbps)", Short: "q8", Args: []string{"-q:a", "8"}},
			{ID: "q6", Label: "q6 (~192 kbps)", Short: "q6", Args: []string{"-q:a", "6"}},
			{ID: "q5", Label: "q5 (~160 kbps)", Short: "q5", Args: []string{"-q:a", "5"}},
			{ID: "q3", Label: "q3 (~112 kbps)", Short: "q3", Args: []string{"-q:a", "3"}},
		},
	},
}

var LossyBitrates = []int{320, 256, 192, 160, 128, 96}

var (
	ErrCodec   = errors.New("pick one of the listed formats")
	ErrQuality = errors.New("pick one of the listed qualities for this format")
)

func Default() Settings {
	return Settings{Lossless: Rule{Codec: Keep}, Lossy: Rule{Codec: Keep}}
}

func Find(id string) (Codec, bool) {
	for _, c := range Codecs {
		if c.ID == id {
			return c, true
		}
	}
	return Codec{}, false
}

func (c Codec) quality(id string) (Quality, bool) {
	for _, q := range c.Qualities {
		if q.ID == id {
			return q, true
		}
	}
	return Quality{}, false
}

func (s Settings) Normalize() Settings {
	if s.Lossless.Codec == "" {
		s.Lossless.Codec = Keep
	}
	if s.Lossy.Codec == "" {
		s.Lossy.Codec = Keep
	}
	if s.Lossless.Codec == Keep {
		s.Lossless.Quality = ""
	} else if c, ok := Find(s.Lossless.Codec); ok && s.Lossless.Quality == "" {
		s.Lossless.Quality = c.Default
	}
	if s.Lossy.Codec == Keep {
		s.Lossy.Quality = ""
	} else if s.Lossy.Quality == "" {
		s.Lossy.Quality = "256"
	}
	return s
}

func (s Settings) Validate() error {
	if r := s.Lossless; r.Codec != Keep {
		c, ok := Find(r.Codec)
		if !ok {
			return ErrCodec
		}
		if _, ok := c.quality(r.Quality); !ok {
			return ErrQuality
		}
	}
	if r := s.Lossy; r.Codec != Keep {
		c, ok := Find(r.Codec)
		if !ok || c.Lossless {
			return ErrCodec
		}
		kbps, err := strconv.Atoi(r.Quality)
		if err != nil || kbps > c.MaxKbps || !slices.Contains(LossyBitrates, kbps) {
			return ErrQuality
		}
	}
	return nil
}

type Target struct {
	Codec   Codec
	Quality Quality
	Kbps    int
	Copy    bool
}

func (t Target) EncodeArgs() []string {
	args := []string{"-c:a", t.Codec.Encoder}
	if t.Kbps > 0 {
		return append(args, "-b:a", strconv.Itoa(t.Kbps)+"k")
	}
	return append(args, t.Quality.Args...)
}

func (t Target) Ext(source string) string {
	if t.Copy {
		return source
	}
	return t.Codec.Ext
}

func (t Target) Label() string {
	switch {
	case t.Copy:
		return ""
	case t.Kbps > 0:
		return strconv.Itoa(t.Kbps)
	}
	return t.Quality.Short
}

func (s Settings) For(info audio.Info) Target {
	if info.Lossless {
		return s.forLossless(info)
	}
	return s.forLossy(info)
}

func (s Settings) forLossless(info audio.Info) Target {
	id, quality := s.Lossless.Codec, s.Lossless.Quality
	if id == Keep || id == "" {
		id, quality = "flac", ""
		if info.Codec == "alac" {
			id = "alac"
		}
	}
	c, ok := Find(id)
	if !ok {
		c, _ = Find("flac")
	}
	q, ok := c.quality(quality)
	if !ok {
		q, _ = c.quality(c.Default)
	}
	return Target{Codec: c, Quality: q}
}

func (s Settings) forLossy(info audio.Info) Target {
	own, known := Find(codecID(info.Codec))
	keep := Target{Codec: own, Copy: true}
	if !known {
		keep.Codec = Codec{ID: info.Codec, Name: strings.ToUpper(info.Codec)}
	}
	if s.Lossy.Codec == Keep || s.Lossy.Codec == "" {
		return keep
	}
	c, ok := Find(s.Lossy.Codec)
	if !ok || c.Lossless {
		return keep
	}
	want, _ := strconv.Atoi(s.Lossy.Quality)
	have := info.Bitrate / 1000
	if known && c.ID == own.ID && (have == 0 || have <= want+8) {
		return keep
	}
	kbps := want
	if have > 0 && have < kbps {
		kbps = nearestBelow(have)
	}
	return Target{Codec: c, Kbps: min(kbps, c.MaxKbps)}
}

func nearestBelow(k int) int {
	best := LossyBitrates[len(LossyBitrates)-1]
	for _, b := range LossyBitrates {
		if b <= k+8 && b > best {
			best = b
		}
	}
	if k < best {
		return max(k, 32)
	}
	return best
}

func codecID(ffmpegCodec string) string {
	switch ffmpegCodec {
	case "mp3", "mp3float":
		return "mp3"
	case "aac", "opus", "vorbis":
		return ffmpegCodec
	}
	return ""
}
