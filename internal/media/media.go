package media

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var (
	ErrUnreachable = errors.New("the server did not answer")
	ErrNotThisType = errors.New("not this kind of server")
	ErrBadKey      = errors.New("the server did not accept this API key")
	ErrNotAdmin    = errors.New("this API key belongs to a user who isn't an admin, and only admins can start scans")
)

type Info struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	ID      string `json:"id"`
	Version string `json:"version"`
}

type Account struct {
	Name string `json:"name"`
}

type Folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

type Backend interface {
	Type() string
	Probe(ctx context.Context) (Info, error)
	Check(ctx context.Context) (Account, error)
	Folders(ctx context.Context) ([]Folder, error)
	Rescan(ctx context.Context, f Folder, rels []string) error
}

type Factory func(c *Client) Backend

type Server struct {
	Backend
	Info Info
	URL  *url.URL
}

func Detect(ctx context.Context, factories []Factory, c *Client) (*Server, error) {
	var lastErr error
	for _, f := range factories {
		b := f(c)
		info, err := b.Probe(ctx)
		if err == nil {
			return &Server{Backend: b, Info: info, URL: c.Base}, nil
		}
		if !errors.Is(err, ErrNotThisType) || lastErr == nil {
			lastErr = err
		}
	}
	if lastErr == nil || errors.Is(lastErr, ErrNotThisType) {
		return nil, ErrUnreachable
	}
	if errors.Is(lastErr, ErrUnreachable) {
		return nil, lastErr
	}
	return nil, fmt.Errorf("%w: %v", ErrUnreachable, lastErr)
}

func ParseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("no server address")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%q is not a server address", raw)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath, u.RawQuery, u.Fragment = "", "", ""
	return u, nil
}
