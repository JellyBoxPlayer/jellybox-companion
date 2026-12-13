package update

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	LatestURL = "https://api.github.com/repos/JellyBoxPlayer/jellybox-companion/releases/latest"
	every     = 12 * time.Hour
)

type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
}

type Checker struct {
	Current string
	URL     string
	Client  *http.Client
	Log     *slog.Logger

	mu     sync.RWMutex
	latest *Release
}

func New(current string, log *slog.Logger) *Checker {
	return &Checker{Current: current, URL: LatestURL, Client: &http.Client{Timeout: 20 * time.Second}, Log: log}
}

func (c *Checker) Available() *Release {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest
}

func (c *Checker) Run(ctx context.Context) {
	if _, ok := parse(c.Current); !ok {
		return
	}
	t := time.NewTimer(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := c.Check(ctx); err != nil {
			c.Log.Debug("update check failed", "err", err)
		}
		t.Reset(every)
	}
}

func (c *Checker) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "JellyBoxCompanion/"+c.Current)
	res, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("github answered %s", res.Status)
	}
	var body struct {
		Tag        string `json:"tag_name"`
		URL        string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return err
	}
	var found *Release
	if !body.Draft && !body.Prerelease && Newer(body.Tag, c.Current) {
		found = &Release{Version: strings.TrimPrefix(body.Tag, "v"), URL: body.URL}
	}
	c.mu.Lock()
	c.latest = found
	c.mu.Unlock()
	return nil
}

func Newer(latest, current string) bool {
	l, ok1 := parse(latest)
	c, ok2 := parse(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range 3 {
		if l.n[i] != c.n[i] {
			return l.n[i] > c.n[i]
		}
	}
	return c.pre != "" && l.pre == ""
}

type version struct {
	n   [3]int
	pre string
}

func parse(s string) (version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s, _, _ = strings.Cut(s, "+")
	s, pre, _ := strings.Cut(s, "-")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return version{}, false
	}
	var v version
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return version{}, false
		}
		v.n[i] = n
	}
	v.pre = pre
	return v, true
}
