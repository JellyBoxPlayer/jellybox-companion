package navidrome

import (
	"context"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

const Type = "subsonic"

type Backend struct {
	c *media.Client
}

func New(c *media.Client) media.Backend { return &Backend{c: c} }

func (b *Backend) Type() string { return Type }

func (b *Backend) Probe(ctx context.Context) (media.Info, error) {
	var ping struct {
		Response struct {
			Status        string `json:"status"`
			Type          string `json:"type"`
			ServerVersion string `json:"serverVersion"`
		} `json:"subsonic-response"`
	}
	if err := b.c.Get(ctx, "/rest/ping.view?f=json&v=1.16.1&c=jellybox-companion", nil, &ping); err != nil {
		if media.Status(err) != 0 {
			return media.Info{}, media.ErrNotThisType
		}
		return media.Info{}, err
	}
	if ping.Response.Status == "" {
		return media.Info{}, media.ErrNotThisType
	}
	name := "Navidrome"
	if t := ping.Response.Type; t != "" && !strings.EqualFold(t, "navidrome") {
		name = t
	}
	return media.Info{Type: Type, Name: name, Version: ping.Response.ServerVersion}, nil
}
