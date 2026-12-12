package process

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os/exec"
	"path"
	"strconv"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

type pcmFormat struct {
	name  string
	bytes int
}

func pcmFor(depth int) pcmFormat {
	switch {
	case depth > 24:
		return pcmFormat{"s32le", 4}
	case depth > 16:
		return pcmFormat{"s24le", 3}
	default:
		return pcmFormat{"s16le", 2}
	}
}

func (w *worker) split(src string, info audio.Info, plans []plan) error {
	pf := pcmFor(info.BitDepth)
	frame := int64(pf.bytes * info.Channels)
	ctx, cancel := context.WithCancel(w.ctx)
	defer cancel()
	dec := exec.CommandContext(ctx, w.o.FFmpeg, "-nostdin", "-v", "error", "-i", w.abs(src),
		"-map", "0:a:0", "-c:a", "pcm_"+pf.name, "-f", pf.name, "-")
	var decErr bytes.Buffer
	dec.Stderr = &decErr
	stdout, err := dec.StdoutPipe()
	if err != nil {
		return err
	}
	if err := dec.Start(); err != nil {
		return fmt.Errorf("ffmpeg could not start: %w", err)
	}
	defer dec.Wait()
	r := bufio.NewReaderSize(stdout, 1<<20)

	var pos int64
	for _, p := range plans {
		start := p.track.Start.Samples(info.SampleRate)
		end := int64(-1)
		if p.track.End > 0 {
			end = p.track.End.Samples(info.SampleRate)
		}
		if start < pos {
			return fmt.Errorf("track %d starts before the previous track ends; the cue sheet looks broken", p.track.Number)
		}
		if skipped, err := io.CopyN(io.Discard, r, (start-pos)*frame); err != nil {
			return w.shortImage(src, p, (pos*frame+skipped)/frame, info.SampleRate, decErr.String())
		}
		pos = start
		n, sum, err := w.encode(r, p, info, pf, end-start, frame)
		if err != nil {
			return err
		}
		if end >= 0 && n < end-start {
			return w.shortImage(src, p, pos+n, info.SampleRate, decErr.String())
		}
		if n == 0 {
			return fmt.Errorf("track %d is empty; the cue sheet doesn't match %s", p.track.Number, path.Base(src))
		}
		pos += n
		if err := w.verify(p, info, pf, sum, n); err != nil {
			return err
		}
		if err := w.finish(p); err != nil {
			return err
		}
	}
	io.Copy(io.Discard, r)
	if err := dec.Wait(); err != nil && ctx.Err() == nil {
		return fmt.Errorf("%s could not be decoded: %s", path.Base(src), firstLine(decErr.String(), err))
	}
	return nil
}

func (w *worker) shortImage(src string, p plan, samples int64, rate int, stderr string) error {
	if strings.TrimSpace(stderr) != "" {
		return fmt.Errorf("%s could not be decoded: %s", path.Base(src), firstLine(stderr, nil))
	}
	return fmt.Errorf("%s ends at %s, but the cue sheet says track %d goes past that. The file or the cue sheet is from a different copy of the album",
		path.Base(src), clock(float64(samples)/float64(rate)), p.track.Number)
}

func (w *worker) encode(r io.Reader, p plan, info audio.Info, pf pcmFormat, samples, frame int64) (int64, []byte, error) {
	dst, err := w.mkdirFor(p.rel)
	if err != nil {
		return 0, nil, err
	}
	args := []string{"-f", pf.name, "-ar", strconv.Itoa(info.SampleRate), "-ac", strconv.Itoa(info.Channels), "-i", "pipe:0", "-map", "0:a"}
	args = append(args, p.target.EncodeArgs()...)
	args = append(args, "-map_metadata", "-1", dst)

	pr, pw := io.Pipe()
	errc := make(chan error, 1)
	go func() {
		errc <- w.ffmpeg(pr, args...)
		pr.Close()
	}()
	h := sha256.New()
	if samples >= 0 {
		r = io.LimitReader(r, samples*frame)
	}
	n, copyErr := io.Copy(io.MultiWriter(pw, h), r)
	pw.Close()
	switch encErr := <-errc; {
	case encErr != nil:
		return 0, nil, fmt.Errorf("track %d could not be encoded: %w", p.track.Number, encErr)
	case copyErr != nil:
		return 0, nil, copyErr
	case n%frame != 0:
		return 0, nil, fmt.Errorf("the decoder stopped in the middle of a sample in track %d", p.track.Number)
	}
	return n / frame, h.Sum(nil), nil
}

func (w *worker) verify(p plan, info audio.Info, pf pcmFormat, want []byte, samples int64) error {
	if !p.target.Codec.Lossless {
		return w.verifyLength(p, info, samples)
	}
	h := sha256.New()
	if err := w.decodeOutput(p, h, "-c:a", "pcm_"+pf.name, "-f", pf.name, "-"); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), want) {
		return fmt.Errorf("track %d: %w", p.track.Number, ErrMismatch)
	}
	return nil
}

type counter struct{ n int64 }

func (c *counter) Write(b []byte) (int, error) {
	c.n += int64(len(b))
	return len(b), nil
}

func (w *worker) verifyLength(p plan, info audio.Info, samples int64) error {
	c := &counter{}
	if err := w.decodeOutput(p, c, "-ar", strconv.Itoa(info.SampleRate), "-ac", "1", "-c:a", "pcm_s16le", "-f", "s16le", "-"); err != nil {
		return err
	}
	got := c.n / 2
	if diff := got - samples; diff > int64(info.SampleRate)/10 || diff < -int64(info.SampleRate)/10 {
		return fmt.Errorf("track %d came out %s long instead of %s: %w", p.track.Number,
			clock(float64(got)/float64(info.SampleRate)), clock(float64(samples)/float64(info.SampleRate)), ErrMismatch)
	}
	return nil
}

func (w *worker) decodeOutput(p plan, out io.Writer, args ...string) error {
	full := append([]string{"-nostdin", "-v", "error", "-i", w.out(p.rel), "-map", "0:a:0"}, args...)
	cmd := exec.CommandContext(w.ctx, w.o.FFmpeg, full...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("track %d could not be checked: %s", p.track.Number, firstLine(stderr.String(), err))
	}
	return nil
}
