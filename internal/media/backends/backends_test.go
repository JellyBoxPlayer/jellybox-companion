package backends

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

func fakeJellyfin(product string) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /base/System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"Id": "srv1", "ServerName": "Home", "ProductName": product, "Version": "10.11.0"})
	})
	return httptest.NewServer(mux)
}

func TestJellyfinIsDetected(t *testing.T) {
	srv := fakeJellyfin("Jellyfin Server")
	defer srv.Close()
	s, err := detect(t, srv.URL+"/base/")
	if err != nil {
		t.Fatal(err)
	}
	if s.Type() != "jellyfin" || s.Info.Name != "Home" || s.Info.ID != "srv1" {
		t.Fatalf("server = %+v", s.Info)
	}
}

func TestEmbyIsDetected(t *testing.T) {
	srv := fakeJellyfin("Emby Server")
	defer srv.Close()
	s, err := detect(t, srv.URL+"/base")
	if err != nil || s.Type() != "emby" {
		t.Fatalf("server = %+v, %v", s, err)
	}
}

func TestNavidromeIsDetected(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/ping.view", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","type":"navidrome","serverVersion":"0.60.0","error":{"code":10}}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s, err := detect(t, srv.URL)
	if err != nil || s.Type() != "subsonic" || s.Info.Name != "Navidrome" {
		t.Fatalf("server = %+v, %v", s, err)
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
