package place

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const StagingDir = ".jellybox-import"

var ignoreFiles = []string{".ignore", ".ndignore"}

type Result struct {
	Path    string `json:"path"`
	Renamed bool   `json:"renamed,omitempty"`
}

func stage(ctx context.Context, src, library, stagingID string) (work, copied string, err error) {
	staging := filepath.Join(library, StagingDir)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", "", err
	}
	for _, name := range ignoreFiles {
		p := filepath.Join(staging, name)
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			os.WriteFile(p, nil, 0o644)
		}
	}
	work = filepath.Join(staging, stagingID)
	if err := os.RemoveAll(work); err != nil {
		return "", "", err
	}
	copied = filepath.Join(work, "album")
	if err := copyTree(ctx, src, copied); err != nil {
		os.RemoveAll(work)
		return "", "", err
	}
	return work, copied, nil
}

func makeParent(library, dir string) error {
	_, statErr := os.Stat(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if errors.Is(statErr, fs.ErrNotExist) {
		matchOwner(library, dir, false)
	}
	return nil
}

func Album(ctx context.Context, src, library, target, stagingID, replace string) (Result, error) {
	work, copied, err := stage(ctx, src, library, stagingID)
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(work)

	final := filepath.Join(library, filepath.FromSlash(target))
	if err := makeParent(library, filepath.Dir(final)); err != nil {
		return Result{}, err
	}
	trash := ""
	if replace != "" {
		trash = filepath.Join(work, "replaced")
		if err := os.Rename(replace, trash); err != nil {
			return Result{}, fmt.Errorf("the old copy could not be moved aside: %w", err)
		}
	}
	res, err := moveIntoPlace(copied, final, library)
	if err != nil {
		if trash != "" {
			os.Rename(trash, replace)
		}
		return Result{}, err
	}
	return res, nil
}

func moveIntoPlace(copied, final, library string) (Result, error) {
	for n := 1; ; n++ {
		name := final
		if n > 1 {
			name = fmt.Sprintf("%s (%d)", final, n)
		}
		if _, err := os.Lstat(name); err == nil {
			continue
		}
		if err := os.Rename(copied, name); err != nil {
			if _, statErr := os.Lstat(name); statErr == nil && n < 100 {
				continue
			}
			return Result{}, err
		}
		matchOwner(library, name, true)
		rel, _ := filepath.Rel(library, name)
		return Result{Path: filepath.ToSlash(rel), Renamed: n > 1}, nil
	}
}

func copyTree(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyVerified(p, target)
	})
}

func copyVerified(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), in)
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	check, err := os.Open(dst)
	if err != nil {
		return err
	}
	defer check.Close()
	h2 := sha256.New()
	m, err := io.Copy(h2, check)
	if err != nil {
		return err
	}
	if m != n || !bytes.Equal(h.Sum(nil), h2.Sum(nil)) {
		return fmt.Errorf("%s was not copied correctly (the copy reads back different)", filepath.Base(src))
	}
	return nil
}
