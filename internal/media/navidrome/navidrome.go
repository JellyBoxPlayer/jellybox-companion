package navidrome

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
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

func (b *Backend) TokenFromRequest(r *http.Request) string {
	v := r.Header.Get("X-ND-Authorization")
	if len(v) > 7 && strings.EqualFold(v[:7], "bearer ") {
		return v[7:]
	}
	return ""
}

func (b *Backend) Validate(ctx context.Context, token string) (media.User, error) {
	c, ok := claims(token)
	if !ok {
		return media.User{}, media.ErrBadToken
	}
	h := http.Header{}
	h.Set("X-ND-Authorization", "Bearer "+token)
	if err := b.c.Get(ctx, "/api/keepalive/keepalive", h, nil); err != nil {
		return media.User{}, media.TokenError(err)
	}
	return media.User{ID: c.UID, Name: c.Sub, Admin: c.Adm}, nil
}

type jwtClaims struct {
	Sub string `json:"sub"`
	UID string `json:"uid"`
	Adm bool   `json:"adm"`
}

func claims(token string) (jwtClaims, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return jwtClaims{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return jwtClaims{}, false
	}
	var c jwtClaims
	if json.Unmarshal(raw, &c) != nil || c.Sub == "" {
		return jwtClaims{}, false
	}
	return c, true
}
