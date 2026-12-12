package process

import (
	"fmt"
	"path"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

func (w *worker) lossy(src string, info audio.Info, plans []plan) error {
	for _, p := range plans {
		var err error
		if p.target.Copy {
			err = w.cutCopy(src, p)
		} else {
			err = w.transcode(src, info, p)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *worker) remux(src string, p plan) error {
	dst, err := w.mkdirFor(p.rel)
	if err != nil {
		return err
	}
	args := []string{"-i", w.abs(src), "-map", "0:a:0", "-c:a", "copy", "-map_metadata", "0", "-metadata", "CUESHEET=", dst}
	if err := w.ffmpeg(nil, args...); err != nil {
		return fmt.Errorf("%s could not be copied: %w", path.Base(src), err)
	}
	return w.finish(p)
}

func (w *worker) cutCopy(src string, p plan) error {
	if !p.track.Cut {
		return w.remux(src, p)
	}
	dst, err := w.mkdirFor(p.rel)
	if err != nil {
		return err
	}
	args := append(cutArgs(p.track), "-i", w.abs(src), "-map", "0:a:0", "-c:a", "copy", "-map_metadata", "-1", dst)
	if err := w.ffmpeg(nil, args...); err != nil {
		return fmt.Errorf("track %d could not be cut: %w", p.track.Number, err)
	}
	return w.finish(p)
}

func (w *worker) transcode(src string, info audio.Info, p plan) error {
	dst, err := w.mkdirFor(p.rel)
	if err != nil {
		return err
	}
	args := append(cutArgs(p.track), "-i", w.abs(src), "-map", "0:a:0")
	args = append(args, p.target.EncodeArgs()...)
	args = append(args, "-map_metadata", "-1", dst)
	if err := w.ffmpeg(nil, args...); err != nil {
		return fmt.Errorf("track %d could not be converted: %w", p.track.Number, err)
	}
	if err := w.verifyLength(p, info, int64(p.track.Duration*float64(info.SampleRate))); err != nil {
		return err
	}
	return w.finish(p)
}

func cutArgs(t intake.PreviewTrack) []string {
	if !t.Cut {
		return nil
	}
	args := []string{"-ss", seconds(t.Start.Seconds())}
	if t.End > 0 {
		args = append(args, "-to", seconds(t.End.Seconds()))
	}
	return args
}
