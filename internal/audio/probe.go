package audio

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

type Info struct {
	Container  string            `json:"container"`
	Codec      string            `json:"codec"`
	Lossless   bool              `json:"lossless"`
	Duration   float64           `json:"duration"`
	Samples    int64             `json:"samples,omitempty"`
	Bitrate    int               `json:"bitrate,omitempty"`
	SampleRate int               `json:"sample_rate"`
	BitDepth   int               `json:"bit_depth,omitempty"`
	Channels   int               `json:"channels"`
	Tags       map[string]string `json:"tags,omitempty"`
	HasCover   bool              `json:"has_cover,omitempty"`
}

func (i Info) Tag(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(i.Tags[strings.ToLower(k)]); v != "" {
			return v
		}
	}
	return ""
}

type Prober interface {
	Probe(ctx context.Context, path string) (Info, error)
}

type FFprobe struct {
	Path string
}

var ErrNoAudio = errors.New("no audio in this file")

var losslessCodecs = map[string]bool{
	"flac": true, "alac": true, "ape": true, "wavpack": true, "tta": true, "mlp": true, "truehd": true,
	"wmalossless": true, "shorten": true, "tak": true,
}

func IsLossless(codec string) bool {
	return losslessCodecs[codec] || strings.HasPrefix(codec, "pcm_") || strings.HasPrefix(codec, "dsd_")
}

func (p FFprobe) Probe(ctx context.Context, path string) (Info, error) {
	bin := p.Path
	if bin == "" {
		bin = "ffprobe"
	}
	out, err := exec.CommandContext(ctx, bin, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", "--", path).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return Info{}, fmt.Errorf("%w: %s", ErrNoAudio, strings.TrimSpace(string(ee.Stderr)))
		}
		return Info{}, err
	}
	return parseFFprobe(out)
}

type ffStream struct {
	CodecType     string            `json:"codec_type"`
	CodecName     string            `json:"codec_name"`
	SampleRate    string            `json:"sample_rate"`
	Channels      int               `json:"channels"`
	BitsPerRaw    string            `json:"bits_per_raw_sample"`
	BitRate       string            `json:"bit_rate"`
	BitsPerSample int               `json:"bits_per_sample"`
	SampleFmt     string            `json:"sample_fmt"`
	Duration      string            `json:"duration"`
	DurationTS    int64             `json:"duration_ts"`
	TimeBase      string            `json:"time_base"`
	Tags          map[string]string `json:"tags"`
	Disposition   map[string]int    `json:"disposition"`
}

func parseFFprobe(out []byte) (Info, error) {
	var res struct {
		Streams []ffStream `json:"streams"`
		Format  struct {
			FormatName string            `json:"format_name"`
			Duration   string            `json:"duration"`
			BitRate    string            `json:"bit_rate"`
			Tags       map[string]string `json:"tags"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return Info{}, err
	}
	info := Info{Container: res.Format.FormatName, Tags: map[string]string{}}
	var stream *ffStream
	for i := range res.Streams {
		s := &res.Streams[i]
		switch {
		case s.CodecType == "audio" && stream == nil:
			stream = s
		case s.CodecType == "video" && s.Disposition["attached_pic"] == 1:
			info.HasCover = true
		}
	}
	if stream == nil {
		return Info{}, ErrNoAudio
	}
	info.Codec = stream.CodecName
	info.Lossless = IsLossless(stream.CodecName)
	info.SampleRate = atoi(stream.SampleRate)
	info.Channels = stream.Channels
	if info.SampleRate == 0 || info.Channels == 0 {
		return Info{}, ErrNoAudio
	}
	info.BitDepth = atoi(stream.BitsPerRaw)
	if info.Lossless && info.BitDepth == 0 {
		info.BitDepth = cmp.Or(stream.BitsPerSample, depthFromSampleFmt(stream.SampleFmt))
	}
	info.Bitrate = cmp.Or(atoi(stream.BitRate), atoi(res.Format.BitRate))
	info.Duration = cmp.Or(parseFloat(res.Format.Duration), parseFloat(stream.Duration))
	if stream.DurationTS > 0 && stream.TimeBase == "1/"+stream.SampleRate {
		info.Samples = stream.DurationTS
	} else {
		info.Samples = int64(math.Round(info.Duration * float64(info.SampleRate)))
	}
	for k, v := range res.Format.Tags {
		info.Tags[strings.ToLower(k)] = v
	}
	for k, v := range stream.Tags {
		if _, ok := info.Tags[strings.ToLower(k)]; !ok {
			info.Tags[strings.ToLower(k)] = v
		}
	}
	return info, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func depthFromSampleFmt(f string) int {
	switch strings.TrimSuffix(f, "p") {
	case "u8":
		return 8
	case "s16":
		return 16
	case "s32", "flt":
		return 32
	}
	return 0
}
