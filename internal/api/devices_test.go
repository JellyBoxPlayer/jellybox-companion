package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/devices"
)

func TestPairingGivesADeviceItsOwnToken(t *testing.T) {
	c, _, music := newTestServer(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{music}}, http.StatusOK, nil)

	player := &client{t: t, base: c.base, http: &http.Client{}}
	var req devices.Request
	player.json(http.MethodPost, "/api/v1/pair", map[string]string{"name": "Living room Mac"}, http.StatusCreated, &req)
	if len(req.Code) != 6 || req.Secret == "" {
		t.Fatalf("pairing request = %+v", req)
	}

	poll := func(secret string) (int, []byte) {
		code, raw, _ := player.do(http.MethodGet, "/api/v1/pair/"+req.ID, nil, map[string]string{pairingSecretHeader: secret})
		return code, raw
	}
	if code, _ := poll(req.Secret); code != http.StatusAccepted {
		t.Fatalf("poll before approval = %d", code)
	}
	if code, _ := poll("guess"); code != http.StatusGone {
		t.Fatalf("poll with a wrong secret = %d", code)
	}

	if code, _, _ := player.do(http.MethodPost, "/api/v1/devices", map[string]string{"code": req.Code}, nil); code != http.StatusUnauthorized {
		t.Fatalf("approval without signing in = %d", code)
	}
	c.json(http.MethodPost, "/api/v1/devices", map[string]string{"code": "AAAAAA"}, http.StatusNotFound, nil)
	var named struct{ Name string }
	c.json(http.MethodGet, "/api/v1/devices/lookup?code="+req.Code[:3]+"-"+req.Code[3:], nil, http.StatusOK, &named)
	if named.Name != "Living room Mac" {
		t.Fatalf("lookup = %+v", named)
	}
	var dev devices.Device
	c.json(http.MethodPost, "/api/v1/devices", map[string]string{"code": req.Code}, http.StatusCreated, &dev)

	code, raw := poll(req.Secret)
	if code != http.StatusOK {
		t.Fatalf("poll after approval = %d %s", code, raw)
	}
	player.json(http.MethodGet, "/api/v1/pair/"+req.ID, nil, http.StatusGone, nil)
	token := tokenFrom(t, raw)

	auth := map[string]string{"Authorization": "Bearer " + token}
	if code, raw, _ := player.do(http.MethodGet, "/api/v1/session", nil, auth); code != http.StatusOK {
		t.Fatalf("device session = %d %s", code, raw)
	}
	if code, _, _ := player.do(http.MethodGet, "/api/v1/jobs", nil, auth); code != http.StatusOK {
		t.Fatalf("device job list = %d", code)
	}
	for _, path := range []string{"/api/v1/setup", "/api/v1/devices"} {
		if code, _, _ := player.do(http.MethodGet, path, nil, auth); code != http.StatusForbidden {
			t.Fatalf("device opened %s = %d", path, code)
		}
	}

	var list []devices.Device
	c.json(http.MethodGet, "/api/v1/devices", nil, http.StatusOK, &list)
	if len(list) != 1 || list[0].Name != "Living room Mac" {
		t.Fatalf("devices = %+v", list)
	}
	c.json(http.MethodDelete, "/api/v1/devices/"+dev.ID, nil, http.StatusNoContent, nil)
	if code, _, _ := player.do(http.MethodGet, "/api/v1/jobs", nil, auth); code != http.StatusUnauthorized {
		t.Fatalf("removed device still works: %d", code)
	}
}

func TestDeviceCanUnpairItself(t *testing.T) {
	c, _, music := newTestServer(t)
	c.json(http.MethodPost, "/api/v1/signup", map[string]string{"username": "owner", "password": "long enough"}, http.StatusOK, nil)
	c.json(http.MethodPut, "/api/v1/setup/libraries", map[string]any{"paths": []string{music}}, http.StatusOK, nil)
	player := &client{t: t, base: c.base, http: &http.Client{}}
	var req devices.Request
	player.json(http.MethodPost, "/api/v1/pair", map[string]string{"name": "Phone"}, http.StatusCreated, &req)
	c.json(http.MethodPost, "/api/v1/devices", map[string]string{"code": req.Code}, http.StatusCreated, nil)
	_, raw, _ := player.do(http.MethodGet, "/api/v1/pair/"+req.ID, nil, map[string]string{pairingSecretHeader: req.Secret})
	auth := map[string]string{"Authorization": "Bearer " + tokenFrom(t, raw)}

	if code, _, _ := player.do(http.MethodDelete, "/api/v1/device", nil, auth); code != http.StatusNoContent {
		t.Fatalf("unpair = %d", code)
	}
	var list []devices.Device
	c.json(http.MethodGet, "/api/v1/devices", nil, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("devices after unpair = %+v", list)
	}
}

func tokenFrom(t *testing.T, raw []byte) string {
	t.Helper()
	var r struct{ Token string }
	if err := json.Unmarshal(raw, &r); err != nil || r.Token == "" {
		t.Fatalf("no token in %s", raw)
	}
	return r.Token
}
