package backends

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

func detect(t *testing.T, rawURL string) (*media.Server, error) {
	t.Helper()
	u, err := media.ParseURL(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return media.Detect(context.Background(), All, media.NewClient(u, "test"))
}

func fakeJellyfin(t *testing.T, product string) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /base/System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"Id": "srv1", "ServerName": "Home", "ProductName": product, "Version": "10.11.0"})
	})
	mux.HandleFunc("GET /base/Users/Me", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), `Client="JellyBox Companion"`) {
			t.Errorf("missing client header: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-Emby-Token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"Id": "u1", "Name": "alex", "Policy": map[string]any{"IsAdministrator": false}})
	})
	return httptest.NewServer(mux)
}

func TestJellyfinFlow(t *testing.T) {
	srv := fakeJellyfin(t, "Jellyfin Server")
	defer srv.Close()
	ctx := context.Background()

	s, err := detect(t, srv.URL+"/base/")
	if err != nil {
		t.Fatal(err)
	}
	if s.Type() != "jellyfin" || s.Info.Name != "Home" || s.Info.ID != "srv1" {
		t.Fatalf("server = %+v", s.Info)
	}
	u, err := s.Validate(ctx, "tok")
	if err != nil || u.ID != "u1" || u.Admin {
		t.Fatalf("validate = %+v, %v", u, err)
	}
	if _, err := s.Validate(ctx, "other"); !errors.Is(err, media.ErrBadToken) {
		t.Fatalf("validate bad token err = %v", err)
	}
}

func TestJellyfinTokenFromRequest(t *testing.T) {
	srv := fakeJellyfin(t, "Jellyfin Server")
	defer srv.Close()
	s, err := detect(t, srv.URL+"/base")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []http.Header{
		{"X-Emby-Token": {"abc"}},
		{"Authorization": {`MediaBrowser Client="JellyBox", Token="abc"`}},
		{"X-Emby-Authorization": {`MediaBrowser Token="abc", Client="x"`}},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header = h
		if got := s.TokenFromRequest(r); got != "abc" {
			t.Errorf("token from %v = %q", h, got)
		}
	}
}

func TestEmbyIsDetected(t *testing.T) {
	srv := fakeJellyfin(t, "Emby Server")
	defer srv.Close()
	s, err := detect(t, srv.URL+"/base")
	if err != nil || s.Type() != "emby" {
		t.Fatalf("server = %+v, %v", s, err)
	}
}

func fakeToken(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "h." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
}

func TestNavidromeFlow(t *testing.T) {
	token := fakeToken(map[string]any{"sub": "alex", "uid": "u9", "adm": true})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/ping.view", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","type":"navidrome","serverVersion":"0.60.0","error":{"code":10}}}`))
	})
	mux.HandleFunc("GET /api/keepalive/keepalive", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-ND-Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"response":"ok"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx := context.Background()

	s, err := detect(t, srv.URL)
	if err != nil || s.Type() != "subsonic" || s.Info.Name != "Navidrome" {
		t.Fatalf("server = %+v, %v", s, err)
	}
	u, err := s.Validate(ctx, token)
	if err != nil || u.ID != "u9" || !u.Admin {
		t.Fatalf("validate = %+v, %v", u, err)
	}
	if _, err := s.Validate(ctx, fakeToken(map[string]any{"sub": "eve", "adm": true})); !errors.Is(err, media.ErrBadToken) {
		t.Fatalf("forged token err = %v", err)
	}
}

func TestDetectNothing(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := detect(t, srv.URL); !errors.Is(err, media.ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
	srv.Close()
	if _, err := detect(t, srv.URL); !errors.Is(err, media.ErrUnreachable) {
		t.Fatalf("closed server err = %v", err)
	}
}

func TestParseURL(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.5:8096":            "http://192.168.1.5:8096",
		"https://music.home/jf/":      "https://music.home/jf",
		" http://nas:4533/?x=1#frag ": "http://nas:4533",
	} {
		u, err := media.ParseURL(in)
		if err != nil || u.String() != want {
			t.Errorf("ParseURL(%q) = %v, %v; want %s", in, u, err, want)
		}
	}
	for _, in := range []string{"", "ftp://x", "http://"} {
		if _, err := media.ParseURL(in); err == nil {
			t.Errorf("ParseURL(%q) should fail", in)
		}
	}
}
