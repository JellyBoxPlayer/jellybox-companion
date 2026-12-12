package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

const Type = "jellyfin"

type Backend struct {
	c        *media.Client
	serverID string
	typ      string
	accept   func(product string) bool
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
	b.serverID = info.ID
	name := info.ServerName
	if name == "" {
		name = strings.ToUpper(b.typ[:1]) + b.typ[1:]
	}
	return media.Info{Type: b.typ, Name: name, ID: info.ID, Version: info.Version}, nil
}

var tokenParam = regexp.MustCompile(`(?i)\btoken="([^"]+)"`)

func (b *Backend) TokenFromRequest(r *http.Request) string {
	for _, h := range []string{"X-Emby-Token", "X-MediaBrowser-Token"} {
		if v := r.Header.Get(h); v != "" {
			return v
		}
	}
	for _, h := range []string{"Authorization", "X-Emby-Authorization"} {
		if m := tokenParam.FindStringSubmatch(r.Header.Get(h)); m != nil {
			return m[1]
		}
	}
	return ""
}

func (b *Backend) Validate(ctx context.Context, token string) (media.User, error) {
	if token == "" {
		return media.User{}, media.ErrBadToken
	}
	auth := fmt.Sprintf(`MediaBrowser Client="JellyBox Companion", Device="jellybox-companion", DeviceId="jellybox-companion-%s", Version="%s", Token="%s"`, b.serverID, b.c.AppVersion, token)
	h := http.Header{}
	h.Set("Authorization", auth)
	h.Set("X-Emby-Authorization", auth)
	h.Set("X-Emby-Token", token)
	var u struct {
		ID     string `json:"Id"`
		Name   string `json:"Name"`
		Policy struct {
			IsAdministrator bool `json:"IsAdministrator"`
		} `json:"Policy"`
	}
	if err := b.c.Get(ctx, "/Users/Me", h, &u); err != nil {
		return media.User{}, media.TokenError(err)
	}
	if u.ID == "" {
		return media.User{}, media.ErrBadToken
	}
	return media.User{ID: u.ID, Name: u.Name, Admin: u.Policy.IsAdministrator}, nil
}
