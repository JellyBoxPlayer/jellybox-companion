package jellyfin

import (
	"context"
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
