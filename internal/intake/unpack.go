package intake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mholt/archives"
)

type Limits struct {
	MaxBytes int64
	MaxFiles int
	MaxDepth int
}

var DefaultLimits = Limits{MaxBytes: 32 << 30, MaxFiles: 20000, MaxDepth: 3}

var ErrTooBig = errors.New("the archive is bigger than allowed")

var archiveSuffixes = []string{".zip", ".7z", ".rar", ".tar", ".tgz", ".tar.gz", ".tar.xz", ".txz", ".tar.bz2", ".tbz2", ".tar.zst"}

func archiveSuffix(name string) string {
	lower := strings.ToLower(name)
	for _, s := range archiveSuffixes {
		if strings.HasSuffix(lower, s) {
			return s
		}
	}
	return ""
}

func IsArchive(name string) bool { return archiveSuffix(name) != "" }

func archiveStem(name string) string {
	if s := archiveSuffix(name); s != "" && len(name) > len(s) {
		return name[:len(name)-len(s)]
	}
	return name
}

type unpacker struct {
	lim   Limits
	bytes int64
	files int
}

func Unpack(ctx context.Context, root string, lim Limits) (warnings []string, err error) {
	u := &unpacker{lim: lim}
	for depth := 0; depth < lim.MaxDepth; depth++ {
		var found []string
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && IsArchive(d.Name()) {
				found = append(found, p)
			}
			return nil
		})
		if len(found) == 0 {
			return warnings, nil
		}
		for _, a := range found {
			rel, _ := filepath.Rel(root, a)
			if err := u.extract(ctx, a); err != nil {
				if errors.Is(err, ErrTooBig) || ctx.Err() != nil {
					return warnings, err
				}
				warnings = append(warnings, fmt.Sprintf("%s could not be opened: %v", rel, err))
				os.Rename(a, a+".unreadable")
				continue
			}
			os.Remove(a)
		}
	}
	return warnings, nil
}

func uniqueDir(p string) string {
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s (%d)", p, i)
		if _, err := os.Stat(c); errors.Is(err, os.ErrNotExist) {
			return c
		}
	}
}

func (u *unpacker) extract(ctx context.Context, archivePath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	format, stream, err := archives.Identify(ctx, filepath.Base(archivePath), f)
	if err != nil {
		return errors.New("not a known archive format")
	}
	ex, ok := format.(archives.Extractor)
	if !ok {
		return errors.New("not an archive")
	}
	dest := uniqueDir(filepath.Join(filepath.Dir(archivePath), archiveStem(filepath.Base(archivePath))))
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return ex.Extract(ctx, stream, func(ctx context.Context, fi archives.FileInfo) error {
		name := path.Clean(strings.ReplaceAll(fi.NameInArchive, `\`, "/"))
		if fi.IsDir() || fi.LinkTarget != "" || !fi.Mode().IsRegular() || skipName(name) {
			return nil
		}
		local := filepath.FromSlash(name)
		if !filepath.IsLocal(local) {
			return nil
		}
		u.files++
		if u.files > u.lim.MaxFiles {
			return ErrTooBig
		}
		target := filepath.Join(dest, local)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := fi.Open()
		if err != nil {
			return err
		}
		defer src.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		remaining := u.lim.MaxBytes - u.bytes
		n, err := io.Copy(out, io.LimitReader(src, remaining+1))
		out.Close()
		u.bytes += n
		if err != nil {
			return err
		}
		if u.bytes > u.lim.MaxBytes {
			return ErrTooBig
		}
		return nil
	})
}

func skipName(name string) bool {
	if strings.HasPrefix(name, "__MACOSX/") {
		return true
	}
	base := path.Base(name)
	return strings.HasPrefix(base, "._") || base == ".DS_Store" || strings.EqualFold(base, "Thumbs.db") || strings.EqualFold(base, "desktop.ini")
}
