package lidarr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

var (
	ErrBadKey     = errors.New("Lidarr didn't accept this API key")
	ErrNotLidarr  = errors.New("no Lidarr answered at this address")
	ErrImportFail = errors.New("Lidarr didn't import the album")
)

type Client struct {
	c    *media.Client
	key  string
	poll time.Duration
}

func New(rawURL, key, appVersion string) (*Client, error) {
	u, err := media.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	return &Client{c: media.NewClient(u, appVersion), key: strings.TrimSpace(key), poll: 2 * time.Second}, nil
}

func (c *Client) URL() string { return c.c.Base.String() }

func (c *Client) headers() http.Header {
	return http.Header{"X-Api-Key": {c.key}}
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	err := c.c.Do(ctx, method, path, c.headers(), body, out)
	if s := media.Status(err); s == http.StatusUnauthorized || s == http.StatusForbidden {
		return ErrBadKey
	}
	return err
}

type Status struct {
	AppName string `json:"appName"`
	Version string `json:"version"`
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	var s Status
	if err := c.do(ctx, http.MethodGet, "/api/v1/system/status", nil, &s); err != nil {
		if media.Status(err) == http.StatusNotFound {
			return s, ErrNotLidarr
		}
		return s, err
	}
	if !strings.EqualFold(s.AppName, "lidarr") {
		return s, ErrNotLidarr
	}
	return s, nil
}

type Release struct {
	ForeignReleaseID string `json:"foreignReleaseId"`
	Title            string `json:"title"`
	TrackCount       int    `json:"trackCount"`
	Monitored        bool   `json:"monitored"`
}

type Album struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	Releases []Release `json:"releases"`
}

func (a *Album) MonitoredRelease() *Release {
	if a == nil {
		return nil
	}
	for i := range a.Releases {
		if a.Releases[i].Monitored {
			return &a.Releases[i]
		}
	}
	return nil
}

type Artist struct {
	ArtistName string `json:"artistName"`
}

type StatusMessage struct {
	Title    string   `json:"title"`
	Messages []string `json:"messages"`
}

type QueueItem struct {
	ID             int             `json:"id"`
	Title          string          `json:"title"`
	Status         string          `json:"status"`
	State          string          `json:"trackedDownloadState"`
	TrackedStatus  string          `json:"trackedDownloadStatus"`
	StatusMessages []StatusMessage `json:"statusMessages"`
	DownloadID     string          `json:"downloadId"`
	DownloadClient string          `json:"downloadClient"`
	OutputPath     string          `json:"outputPath"`
	Album          *Album          `json:"album"`
	Artist         *Artist         `json:"artist"`
}

func (q QueueItem) Stuck() bool {
	if !strings.EqualFold(q.Status, "completed") || q.DownloadID == "" || q.OutputPath == "" || q.Album == nil {
		return false
	}
	switch strings.ToLower(q.State) {
	case "importfailed", "importblocked":
		return true
	case "importpending":
		return strings.EqualFold(q.TrackedStatus, "warning")
	}
	return false
}

type queuePage struct {
	TotalRecords int         `json:"totalRecords"`
	Records      []QueueItem `json:"records"`
}

func (c *Client) Queue(ctx context.Context) ([]QueueItem, error) {
	var out []QueueItem
	for page := 1; page <= 20; page++ {
		var p queuePage
		path := fmt.Sprintf("/api/v1/queue?page=%d&pageSize=100&includeAlbum=true&includeArtist=true", page)
		if err := c.do(ctx, http.MethodGet, path, nil, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Records...)
		if len(p.Records) == 0 || len(out) >= p.TotalRecords {
			break
		}
	}
	return out, nil
}

type command struct {
	ID         int    `json:"id"`
	Status     string `json:"status"`
	Result     string `json:"result"`
	Message    string `json:"message"`
	Exception  string `json:"exception"`
	Completion string `json:"completionMessage"`
}

func (c *Client) Import(ctx context.Context, path, downloadID string, wait time.Duration) error {
	body := map[string]string{"name": "DownloadedAlbumsScan", "path": path, "downloadClientId": downloadID, "importMode": "move"}
	var cmd command
	if err := c.do(ctx, http.MethodPost, "/api/v1/command", body, &cmd); err != nil {
		return err
	}
	if cmd.ID == 0 {
		return errors.New("Lidarr didn't start the import")
	}
	deadline := time.Now().Add(wait)
	for {
		switch strings.ToLower(cmd.Status) {
		case "completed":
			if strings.EqualFold(cmd.Result, "unsuccessful") {
				return ErrImportFail
			}
			return nil
		case "failed", "aborted", "cancelled", "orphaned":
			reason := cmd.Exception
			if reason == "" {
				reason = cmd.Message
			}
			if reason == "" {
				reason = cmd.Status
			}
			return fmt.Errorf("%w (%s)", ErrImportFail, reason)
		}
		if time.Now().After(deadline) {
			return errors.New("Lidarr is still importing; check Activity in Lidarr")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.poll):
		}
		if err := c.do(ctx, http.MethodGet, "/api/v1/command/"+url.PathEscape(fmt.Sprint(cmd.ID)), nil, &cmd); err != nil {
			return err
		}
	}
}

func (c *Client) StillQueued(ctx context.Context, downloadID string) (bool, error) {
	items, err := c.Queue(ctx)
	if err != nil {
		return false, err
	}
	for _, q := range items {
		if q.DownloadID == downloadID && !strings.EqualFold(q.State, "imported") {
			return true, nil
		}
	}
	return false, nil
}

type RootFolder struct {
	Path       string `json:"path"`
	Accessible bool   `json:"accessible"`
}

func (c *Client) RootFolders(ctx context.Context) ([]RootFolder, error) {
	var out []RootFolder
	return out, c.do(ctx, http.MethodGet, "/api/v1/rootfolder", nil, &out)
}

type Entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type Listing struct {
	Directories []Entry `json:"directories"`
	Files       []Entry `json:"files"`
}

func (c *Client) List(ctx context.Context, dir string) (Listing, error) {
	var l Listing
	q := url.Values{"path": {dir}, "includeFiles": {"true"}, "allowFoldersWithoutTrailingSlashes": {"true"}}
	return l, c.do(ctx, http.MethodGet, "/api/v1/filesystem?"+q.Encode(), nil, &l)
}

func (c *Client) FileNames(ctx context.Context, dir string) ([]string, error) {
	l, err := c.List(ctx, dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(l.Files))
	for _, f := range l.Files {
		names = append(names, f.Name)
	}
	return names, nil
}

func JoinPath(base string, parts ...string) string {
	sep := "/"
	if strings.Contains(base, `\`) && !strings.Contains(base, "/") {
		sep = `\`
	}
	out := strings.TrimRight(base, `/\`)
	for _, p := range parts {
		out += sep + p
	}
	return out
}
