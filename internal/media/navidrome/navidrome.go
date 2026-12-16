package navidrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

const Type = "subsonic"

var ErrTooOld = errors.New("API keys need Navidrome 0.65 or newer")

type Backend struct {
	c         *media.Client
	navidrome bool
	version   string
}

func New(c *media.Client) media.Backend { return &Backend{c: c} }

func (b *Backend) Type() string { return Type }

type envelope struct {
	Response json.RawMessage `json:"subsonic-response"`
}

type status struct {
	Status        string `json:"status"`
	Type          string `json:"type"`
	ServerVersion string `json:"serverVersion"`
	Error         *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (b *Backend) call(ctx context.Context, method string, q url.Values, out any) (status, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("f", "json")
	q.Set("v", "1.16.1")
	q.Set("c", "jellybox-companion")
	if b.c.Key != "" {
		q.Set("apiKey", b.c.Key)
	}
	var env envelope
	if err := b.c.Get(ctx, "/rest/"+method+".view?"+q.Encode(), nil, &env); err != nil {
		return status{}, err
	}
	var st status
	if json.Unmarshal(env.Response, &st) != nil || st.Status == "" {
		return status{}, media.ErrNotThisType
	}
	if out != nil && st.Status == "ok" {
		if err := json.Unmarshal(env.Response, out); err != nil {
			return st, err
		}
	}
	return st, nil
}

func (b *Backend) checked(st status, err error) error {
	if err != nil {
		return err
	}
	if st.Status == "ok" {
		return nil
	}
	code, msg := 0, ""
	if st.Error != nil {
		code, msg = st.Error.Code, st.Error.Message
	}
	switch code {
	case 40, 44:
		return media.ErrBadKey
	case 42, 43:
		return ErrTooOld
	case 50:
		return media.ErrNotAdmin
	}
	return fmt.Errorf("the server answered: %s", msg)
}

func (b *Backend) Probe(ctx context.Context) (media.Info, error) {
	st, err := b.call(ctx, "ping", nil, nil)
	if err != nil {
		if media.Status(err) != 0 {
			return media.Info{}, media.ErrNotThisType
		}
		return media.Info{}, err
	}
	name := "Navidrome"
	b.navidrome = st.Type == "" || strings.EqualFold(st.Type, "navidrome")
	if !b.navidrome {
		name = st.Type
	}
	b.version = st.ServerVersion
	return media.Info{Type: Type, Name: name, Version: st.ServerVersion}, nil
}

func TooOld(version string) bool {
	fields := strings.Fields(version)
	if len(fields) == 0 {
		return false
	}
	parts := strings.SplitN(fields[0], ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	return major == 0 && minor < 65
}

func (b *Backend) Check(ctx context.Context) (media.Account, error) {
	if b.navidrome && TooOld(b.version) {
		return media.Account{}, ErrTooOld
	}
	if b.c.Key == "" {
		return media.Account{}, media.ErrBadKey
	}
	var info struct {
		TokenInfo struct {
			Username string `json:"username"`
		} `json:"tokenInfo"`
	}
	if err := b.checked(b.call(ctx, "tokenInfo", nil, &info)); err != nil {
		return media.Account{}, err
	}
	var user struct {
		User struct {
			AdminRole bool `json:"adminRole"`
		} `json:"user"`
	}
	name := info.TokenInfo.Username
	if err := b.checked(b.call(ctx, "getUser", url.Values{"username": {name}}, &user)); err != nil {
		return media.Account{}, err
	}
	if !user.User.AdminRole {
		return media.Account{}, media.ErrNotAdmin
	}
	return media.Account{Name: name}, nil
}

func (b *Backend) Folders(ctx context.Context) ([]media.Folder, error) {
	var res struct {
		MusicFolders struct {
			MusicFolder []struct {
				ID   json.Number `json:"id"`
				Name string      `json:"name"`
			} `json:"musicFolder"`
		} `json:"musicFolders"`
	}
	if err := b.checked(b.call(ctx, "getMusicFolders", nil, &res)); err != nil {
		return nil, err
	}
	var out []media.Folder
	for _, f := range res.MusicFolders.MusicFolder {
		out = append(out, media.Folder{ID: f.ID.String(), Name: f.Name})
	}
	return out, nil
}

func (b *Backend) Rescan(ctx context.Context, f media.Folder, rels []string) error {
	if f.ID != "" {
		q := url.Values{}
		for _, rel := range rels {
			q.Add("target", f.ID+":"+rel)
		}
		err := b.checked(b.call(ctx, "startScan", q, nil))
		if err == nil || errors.Is(err, media.ErrBadKey) || errors.Is(err, media.ErrNotAdmin) {
			return err
		}
	}
	return b.checked(b.call(ctx, "startScan", nil, nil))
}
