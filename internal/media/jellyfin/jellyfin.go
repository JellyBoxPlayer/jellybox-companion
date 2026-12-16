package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

const Type = "jellyfin"

type Backend struct {
	c      *media.Client
	typ    string
	accept func(product string) bool
}

func New(c *media.Client) media.Backend {
	return NewVariant(c, Type, func(product string) bool { return !strings.Contains(product, "Emby") })
}

func NewVariant(c *media.Client, typ string, accept func(product string) bool) *Backend {
	return &Backend{c: c, typ: typ, accept: accept}
}

func (b *Backend) Type() string { return b.typ }

func (b *Backend) Probe(ctx context.Context) (media.Info, error) {
	var info struct {
		ID          string `json:"Id"`
		ServerName  string `json:"ServerName"`
		ProductName string `json:"ProductName"`
		Version     string `json:"Version"`
	}
	if err := b.c.Get(ctx, "/System/Info/Public", nil, &info); err != nil {
		if media.Status(err) != 0 {
			return media.Info{}, media.ErrNotThisType
		}
		return media.Info{}, err
	}
	if info.ID == "" || !b.accept(info.ProductName) {
		return media.Info{}, media.ErrNotThisType
	}
	name := info.ServerName
	if name == "" {
		name = strings.ToUpper(b.typ[:1]) + b.typ[1:]
	}
	return media.Info{Type: b.typ, Name: name, ID: info.ID, Version: info.Version}, nil
}

func (b *Backend) auth() http.Header {
	h := http.Header{}
	h.Set("Authorization", fmt.Sprintf(`MediaBrowser Client="JellyBox Companion", Version="%s", Token="%s"`, b.c.AppVersion, b.c.Key))
	h.Set("X-Emby-Token", b.c.Key)
	return h
}

func (b *Backend) Check(ctx context.Context) (media.Account, error) {
	if b.c.Key == "" {
		return media.Account{}, media.ErrBadKey
	}
	if err := b.c.Get(ctx, "/System/Info", b.auth(), nil); err != nil {
		return media.Account{}, media.KeyError(err)
	}
	return media.Account{Name: "API key"}, nil
}

func (b *Backend) Folders(ctx context.Context) ([]media.Folder, error) {
	var libs []struct {
		Name           string   `json:"Name"`
		CollectionType string   `json:"CollectionType"`
		Locations      []string `json:"Locations"`
	}
	if err := b.c.Get(ctx, "/Library/VirtualFolders", b.auth(), &libs); err != nil {
		return nil, media.KeyError(err)
	}
	var out []media.Folder
	for _, l := range libs {
		if !strings.EqualFold(l.CollectionType, "music") {
			continue
		}
		for _, loc := range l.Locations {
			out = append(out, media.Folder{ID: loc, Name: l.Name, Path: loc})
		}
	}
	return out, nil
}

func (b *Backend) Rescan(ctx context.Context, f media.Folder, rels []string) error {
	if f.Path == "" {
		return media.KeyError(b.c.Post(ctx, "/Library/Refresh", b.auth(), nil))
	}
	sep := "/"
	if strings.Contains(f.Path, `\`) && !strings.Contains(f.Path, "/") {
		sep = `\`
	}
	updates := make([]map[string]string, 0, len(rels))
	for _, rel := range rels {
		full := strings.TrimRight(f.Path, `/\`) + sep + strings.ReplaceAll(rel, "/", sep)
		updates = append(updates, map[string]string{"Path": full, "UpdateType": "Created"})
	}
	return media.KeyError(b.c.Post(ctx, "/Library/Media/Updated", b.auth(), map[string]any{"Updates": updates}))
}
