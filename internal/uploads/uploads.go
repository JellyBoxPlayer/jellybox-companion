package uploads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	"github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
	tuslog "golang.org/x/exp/slog"
)

var (
	ErrNotFound   = errors.New("upload not found")
	ErrIncomplete = errors.New("upload is not finished")
	ErrNotYours   = errors.New("upload belongs to someone else")
)

const ownerKey = "jbx_owner"

type ownerCtxKey struct{}

func WithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, ownerCtxKey{}, owner)
}

func ownerFrom(ctx context.Context) string {
	v, _ := ctx.Value(ownerCtxKey{}).(string)
	return v
}

type Store struct {
	Dir     string
	MaxSize int64
	log     *tuslog.Logger
}

func New(dir string, maxSize int64) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	quiet := tuslog.New(tuslog.NewTextHandler(os.Stderr, &tuslog.HandlerOptions{Level: tuslog.LevelWarn}))
	return &Store{Dir: dir, MaxSize: maxSize, log: quiet}, nil
}

func (s *Store) Handler(basePath string) (*handler.Handler, error) {
	composer := handler.NewStoreComposer()
	filestore.New(s.Dir).UseIn(composer)
	memorylocker.New().UseIn(composer)
	return handler.NewHandler(handler.Config{
		BasePath:                basePath,
		StoreComposer:           composer,
		MaxSize:                 s.MaxSize,
		RespectForwardedHeaders: false,
		Logger:                  s.log,
		PreUploadCreateCallback: func(hook handler.HookEvent) (handler.HTTPResponse, handler.FileInfoChanges, error) {
			owner := ownerFrom(hook.Context)
			if owner == "" {
				return handler.HTTPResponse{}, handler.FileInfoChanges{}, handler.NewError("ERR_UNAUTHORIZED", "sign in first", http.StatusUnauthorized)
			}
			meta := handler.MetaData{}
			maps.Copy(meta, hook.Upload.MetaData)
			meta[ownerKey] = owner
			return handler.HTTPResponse{}, handler.FileInfoChanges{MetaData: meta}, nil
		},
	})
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type Upload struct {
	ID     string
	Name   string
	Size   int64
	Offset int64
	Owner  string
}

func (s *Store) Get(id string) (Upload, error) {
	if !validID.MatchString(id) {
		return Upload{}, ErrNotFound
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir, id+".info"))
	if errors.Is(err, os.ErrNotExist) {
		return Upload{}, ErrNotFound
	}
	if err != nil {
		return Upload{}, err
	}
	var info handler.FileInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return Upload{}, err
	}
	var offset int64
	if st, err := os.Stat(filepath.Join(s.Dir, id)); err == nil {
		offset = st.Size()
	}
	return Upload{ID: id, Name: SafeName(info.MetaData), Size: info.Size, Offset: offset, Owner: info.MetaData[ownerKey]}, nil
}

func (s *Store) CheckOwner(id, owner string) error {
	u, err := s.Get(id)
	if err != nil {
		return err
	}
	if u.Owner != owner {
		return ErrNotYours
	}
	return nil
}

func (s *Store) Take(id, owner, destDir string) (string, error) {
	u, err := s.Get(id)
	if err != nil {
		return "", err
	}
	if u.Owner != owner {
		return "", ErrNotYours
	}
	if u.Offset != u.Size {
		return "", ErrIncomplete
	}
	dest := filepath.Join(destDir, filepath.FromSlash(u.Name))
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	dest = uniqueFile(dest)
	if err := os.Rename(filepath.Join(s.Dir, id), dest); err != nil {
		return "", err
	}
	os.Remove(filepath.Join(s.Dir, id+".info"))
	os.Remove(filepath.Join(s.Dir, id+".lock"))
	rel, _ := filepath.Rel(destDir, dest)
	return filepath.ToSlash(rel), nil
}

func (s *Store) Cleanup(olderThan time.Duration) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-olderThan)
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(s.Dir, e.Name()))
		}
	}
}

func SafeName(meta handler.MetaData) string {
	name := meta["relativePath"]
	if name == "" {
		name = meta["filename"]
	}
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Clean("/" + name)[1:]
	var parts []string
	for _, p := range strings.Split(name, "/") {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "upload"
	}
	out := strings.Join(parts, "/")
	if !filepath.IsLocal(filepath.FromSlash(out)) {
		return path.Base(out)
	}
	return out
}

func uniqueFile(p string) string {
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(c); errors.Is(err, os.ErrNotExist) {
			return c
		}
	}
}
