package musicbrainz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"go.uploadedlobster.com/mbtypes"
	mb "go.uploadedlobster.com/musicbrainzws2"
	"golang.org/x/time/rate"
)

const (
	projectURL   = "https://github.com/JellyBoxPlayer/jellybox-companion"
	coverArtBase = "https://coverartarchive.org"
	cacheAge     = 30 * 24 * time.Hour
	coverWidth   = 1200
)

var releaseIncludes = []string{"artist-credits", "recordings", "release-groups", "labels", "isrcs", "genres", "discids"}

type Cache interface {
	Cached(ctx context.Context, key string, maxAge time.Duration) ([]byte, bool)
	Cache(ctx context.Context, key string, body []byte) error
}

type Client struct {
	ws   *mb.Client
	http *http.Client
}

func New(version string, cache Cache) *Client {
	limited := &transport{base: http.DefaultTransport, limit: rate.NewLimiter(rate.Every(1100*time.Millisecond), 1), cache: cache}
	hc := &http.Client{Transport: limited, Timeout: 30 * time.Second}
	ws := mb.NewWithHTTPClient(mb.AppInfo{Name: "JellyBoxCompanion", Version: version, URL: projectURL}, hc)
	return &Client{ws: ws, http: &http.Client{Timeout: 60 * time.Second}}
}

func (c *Client) Release(ctx context.Context, id string) (mb.Release, error) {
	return c.ws.LookupRelease(ctx, mbtypes.MBID(id), mb.IncludesFilter{Includes: releaseIncludes})
}

func (c *Client) DiscID(ctx context.Context, id, toc string) (mb.DiscID, error) {
	return c.ws.LookupDiscID(ctx, id, mb.DiscIDFilter{TOC: toc, Includes: releaseIncludes})
}

func (c *Client) SearchReleases(ctx context.Context, query string, limit int) ([]mb.Release, error) {
	res, err := c.ws.SearchReleases(ctx, mb.SearchFilter{Query: query}, mb.Paginator{Limit: limit})
	return res.Releases, err
}

var ErrNoCover = errors.New("no cover art")

func (c *Client) Cover(ctx context.Context, kind, id, dst string) error {
	url := fmt.Sprintf("%s/%s/%s/front-%d", coverArtBase, kind, id, coverWidth)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.ws.UserAgent())
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrNoCover
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cover art archive answered %s", resp.Status)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 32<<20)); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

type transport struct {
	base  http.RoundTripper
	limit *rate.Limiter
	cache Cache
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	key := req.URL.String()
	if req.Method == http.MethodGet && t.cache != nil {
		if body, ok := t.cache.Cached(req.Context(), key, cacheAge); ok {
			return &http.Response{
				StatusCode: http.StatusOK, Status: "200 OK", Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
				Header: http.Header{"Content-Type": {"application/json"}},
				Body:   io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req,
			}, nil
		}
	}
	if err := t.limit.Wait(req.Context()); err != nil {
		return nil, err
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil || req.Method != http.MethodGet || t.cache == nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	t.cache.Cache(req.Context(), key, body)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}
