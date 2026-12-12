package process

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

const maxEmbedBytes = 1536 << 10

func (w *worker) prepareCover(tmp string) (string, error) {
	src := w.o.Cover
	if src == "" {
		var err error
		if src, err = w.coverSource(filepath.Join(tmp, "extracted")); err != nil || src == "" {
			return "", err
		}
	}
	ext, err := imageExt(src)
	if err != nil {
		return "", err
	}
	name := "cover" + ext
	if err := copyFile(src, filepath.Join(w.o.OutDir, name)); err != nil {
		return "", err
	}
	w.result.Cover = name
	w.result.Files = append(w.result.Files, name)
	if st, err := os.Stat(src); err == nil && st.Size() > maxEmbedBytes {
		small := filepath.Join(tmp, "embed.jpg")
		if err := w.ffmpeg(nil, "-i", src, "-vf", "scale='min(1200,iw)':-2", "-q:v", "3", "-frames:v", "1", small); err != nil {
			return "", err
		}
		return small, nil
	}
	return src, nil
}

func (w *worker) coverSource(extractTo string) (string, error) {
	if w.album.Cover != "" {
		return w.abs(w.album.Cover), nil
	}
	for _, s := range w.album.Sources {
		if !s.Info.HasCover {
			continue
		}
		if err := w.ffmpeg(nil, "-i", w.abs(s.Path), "-map", "0:v:0", "-c:v", "copy", "-frames:v", "1", "-f", "image2", extractTo); err != nil {
			return "", err
		}
		return extractTo, nil
	}
	return "", nil
}

func imageExt(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 8)
	if _, err := io.ReadFull(f, head); err != nil {
		return "", errors.New("the image file is too short")
	}
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg", nil
	case bytes.HasPrefix(head, []byte("\x89PNG")):
		return ".png", nil
	}
	return "", errors.New("only JPEG and PNG covers are supported")
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func LocalCover(ctx context.Context, ffmpeg string, a intake.Album, inputDir, dstBase string) (string, error) {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	w := &worker{ctx: ctx, o: Options{FFmpeg: ffmpeg, InputDir: inputDir}, album: a}
	extracted := dstBase + ".extract"
	defer os.Remove(extracted)
	src, err := w.coverSource(extracted)
	if err != nil || src == "" {
		return "", err
	}
	ext, err := imageExt(src)
	if err != nil {
		return "", err
	}
	dst := dstBase + ext
	return dst, copyFile(src, dst)
}
