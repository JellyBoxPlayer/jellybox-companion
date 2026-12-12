package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
)

type Options struct {
	FFmpeg   string
	InputDir string
	OutDir   string
	Cover    string
	Layout   layout.Layout
	Convert  convert.Settings
	Progress func(done float64)
}

type Result struct {
	Files    []string `json:"files"`
	Cover    string   `json:"cover,omitempty"`
	Warnings []string `json:"warnings"`
}

var ErrMismatch = errors.New("the converted audio does not match the original")

type worker struct {
	ctx       context.Context
	o         Options
	album     intake.Album
	coverData []byte
	total     float64
	done      float64
	result    Result
}

func Album(ctx context.Context, a intake.Album, o Options) (Result, error) {
	if o.FFmpeg == "" {
		o.FFmpeg = "ffmpeg"
	}
	if o.Progress == nil {
		o.Progress = func(float64) {}
	}
	o.Convert = o.Convert.Normalize()
	if err := os.RemoveAll(o.OutDir); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return Result{}, err
	}
	tmp := o.OutDir + ".tmp"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmp)

	w := &worker{ctx: ctx, o: o, album: a, result: Result{Files: []string{}, Warnings: []string{}}}
	for _, t := range a.Preview.Tracks {
		w.total += max(t.Duration, 1)
	}
	embed, err := w.prepareCover(tmp)
	if err != nil {
		w.result.Warnings = append(w.result.Warnings, "The cover could not be used: "+err.Error())
	} else if embed != "" {
		w.coverData, _ = os.ReadFile(embed)
	}

	groups, order := w.plan()
	for _, src := range order {
		info, ok := w.info(src)
		if !ok {
			return Result{}, fmt.Errorf("%s is missing from the album", src)
		}
		plans := groups[src]
		whole := len(plans) == 1 && !plans[0].track.Cut
		var err error
		switch {
		case strings.HasPrefix(info.Codec, "dsd_"):
			err = fmt.Errorf("%s is DSD audio, which the companion can't convert yet", path.Base(src))
		case strings.HasPrefix(info.Codec, "pcm_f"):
			err = fmt.Errorf("%s is 32-bit float audio, which the companion can't convert yet", path.Base(src))
		case info.Lossless && whole && info.Codec == plans[0].target.Codec.ID:
			err = w.remux(src, plans[0])
		case info.Lossless:
			err = w.split(src, info, plans)
		default:
			err = w.lossy(src, info, plans)
		}
		if err != nil {
			return Result{}, err
		}
	}
	sort.Strings(w.result.Files)
	return w.result, nil
}

func (w *worker) abs(rel string) string {
	return filepath.Join(w.o.InputDir, filepath.FromSlash(rel))
}

func (w *worker) out(rel string) string {
	return filepath.Join(w.o.OutDir, filepath.FromSlash(rel))
}

func (w *worker) mkdirFor(rel string) (string, error) {
	dst := w.out(rel)
	return dst, os.MkdirAll(filepath.Dir(dst), 0o755)
}

func (w *worker) info(src string) (audio.Info, bool) {
	for _, s := range w.album.Sources {
		if s.Path == src {
			return s.Info, true
		}
	}
	return audio.Info{}, false
}

func (w *worker) ffmpeg(stdin io.Reader, args ...string) error {
	var full []string
	if stdin == nil {
		full = append(full, "-nostdin")
	}
	full = append(full, "-v", "error", "-y")
	cmd := exec.CommandContext(w.ctx, w.o.FFmpeg, append(full, args...)...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if w.ctx.Err() != nil {
			return w.ctx.Err()
		}
		return errors.New(firstLine(stderr.String(), err))
	}
	return nil
}

func firstLine(s string, fallback error) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	if fallback != nil {
		return fallback.Error()
	}
	return "unknown error"
}

func seconds(s float64) string {
	return strconv.FormatFloat(s, 'f', 6, 64)
}

func clock(s float64) string {
	t := int(s)
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
