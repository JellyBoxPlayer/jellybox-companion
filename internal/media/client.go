package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	Base       *url.URL
	HTTP       *http.Client
	AppVersion string
	Key        string
}

func NewClient(base *url.URL, appVersion string) *Client {
	return &Client{Base: base, HTTP: &http.Client{Timeout: 15 * time.Second}, AppVersion: appVersion}
}

type StatusError struct {
	Status int
	Path   string
}

func (e *StatusError) Error() string { return fmt.Sprintf("%s answered %d", e.Path, e.Status) }

func Status(err error) int {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Status
	}
	return 0
}

func (c *Client) URL(path string) string {
	rawPath, rawQuery, _ := strings.Cut(path, "?")
	u := *c.Base
	u.Path = c.Base.Path + rawPath
	u.RawPath = ""
	u.RawQuery = rawQuery
	return u.String()
}

func (c *Client) Do(ctx context.Context, method, path string, headers http.Header, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL(path), r)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "JellyBoxCompanion/"+c.AppVersion)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return &StatusError{Status: resp.StatusCode, Path: strings.SplitN(path, "?", 2)[0]}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func (c *Client) Get(ctx context.Context, path string, headers http.Header, out any) error {
	return c.Do(ctx, http.MethodGet, path, headers, nil, out)
}

func (c *Client) Post(ctx context.Context, path string, headers http.Header, body any) error {
	return c.Do(ctx, http.MethodPost, path, headers, body, nil)
}

func KeyError(err error) error {
	switch Status(err) {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrBadKey
	}
	return err
}
