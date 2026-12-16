package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/devices"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/jobs"
)

func TestLidarrJobsShowOnThePageButNotInThePlayer(t *testing.T) {
	c, _, music, _, jm := newTestServerWithJobs(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{music}}, http.StatusOK, nil)

	rip := filepath.Join(t.TempDir(), "rip")
	os.MkdirAll(rip, 0o755)
	os.WriteFile(filepath.Join(rip, "image.cue"), []byte("x"), 0o644)
	lj, err := jm.FromLidarr(context.Background(), jobs.LidarrOrigin{DownloadID: "HASH"}, rip)
	if err != nil {
		t.Fatal(err)
	}

	var list []jobs.Job
	c.json(http.MethodGet, "/api/v1/jobs", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != lj.ID || list[0].Lidarr == nil {
		t.Fatalf("owner's list = %+v", list)
	}

	player := &client{t: t, base: c.base, http: &http.Client{}}
	var req devices.Request
	player.json(http.MethodPost, "/api/v1/pair", map[string]string{"name": "Mac"}, http.StatusCreated, &req)
	c.json(http.MethodPost, "/api/v1/devices", map[string]string{"code": req.Code}, http.StatusCreated, nil)
	_, raw, _ := player.do(http.MethodGet, "/api/v1/pair/"+req.ID, nil, map[string]string{pairingSecretHeader: req.Secret})
	auth := map[string]string{"Authorization": "Bearer " + tokenFrom(t, raw)}

	code, body, _ := player.do(http.MethodGet, "/api/v1/jobs", nil, auth)
	if code != http.StatusOK || string(body) != "[]" {
		t.Fatalf("player's list = %d %s", code, body)
	}
}
