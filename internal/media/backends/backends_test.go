package backends

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/navidrome"
)

func detect(t *testing.T, rawURL string) (*media.Server, error) {
	t.Helper()
	u, err := media.ParseURL(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return media.Detect(context.Background(), All, media.NewClient(u, "test"))
}

type fakeJF struct {
	product string
	scanned []string
	refresh int
}

func (f *fakeJF) server(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /base/System/Info/Public", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"Id": "srv1", "ServerName": "Home", "ProductName": f.product, "Version": "10.11.0"})
	})
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Emby-Token") != "key1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /base/System/Info", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) }))
	mux.HandleFunc("GET /base/Library/VirtualFolders", authed(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"Name":"Music","CollectionType":"music","Locations":["/data/music"]},{"Name":"Films","CollectionType":"movies","Locations":["/data/films"]}]`))
	}))
	mux.HandleFunc("POST /base/Library/Media/Updated", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Updates []struct{ Path, UpdateType string }
		}
		json.NewDecoder(r.Body).Decode(&body)
		for _, u := range body.Updates {
			f.scanned = append(f.scanned, u.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /base/Library/Refresh", authed(func(w http.ResponseWriter, r *http.Request) {
		f.refresh++
		w.WriteHeader(http.StatusNoContent)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func detectWithKey(t *testing.T, rawURL, key string) *media.Server {
	t.Helper()
	u, _ := media.ParseURL(rawURL)
	c := media.NewClient(u, "test")
	c.Key = key
	s, err := media.Detect(context.Background(), All, c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestJellyfinIsDetected(t *testing.T) {
	srv := (&fakeJF{product: "Jellyfin Server"}).server(t)
	s, err := detect(t, srv.URL+"/base/")
	if err != nil {
		t.Fatal(err)
	}
	if s.Type() != "jellyfin" || s.Info.Name != "Home" || s.Info.ID != "srv1" {
		t.Fatalf("server = %+v", s.Info)
	}
}

func TestEmbyIsDetected(t *testing.T) {
	srv := (&fakeJF{product: "Emby Server"}).server(t)
	s, err := detect(t, srv.URL+"/base")
	if err != nil || s.Type() != "emby" {
		t.Fatalf("server = %+v, %v", s, err)
	}
}

func TestJellyfinKeyFoldersAndScan(t *testing.T) {
	jf := &fakeJF{product: "Jellyfin Server"}
	srv := jf.server(t)
	ctx := context.Background()
	if _, err := detectWithKey(t, srv.URL+"/base", "wrong").Check(ctx); !errors.Is(err, media.ErrBadKey) {
		t.Fatalf("wrong key err = %v", err)
	}
	s := detectWithKey(t, srv.URL+"/base", "key1")
	if _, err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}
	folders, err := s.Folders(ctx)
	if err != nil || len(folders) != 1 || folders[0].Path != "/data/music" {
		t.Fatalf("folders = %+v, %v", folders, err)
	}
	if err := s.Rescan(ctx, folders[0], []string{"Band/Record (2004)", "Band/Other (2005)"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Rescan(ctx, media.Folder{}, []string{"Band/Record (2004)"}); err != nil {
		t.Fatal(err)
	}
	if len(jf.scanned) != 2 || jf.scanned[0] != "/data/music/Band/Record (2004)" || jf.scanned[1] != "/data/music/Band/Other (2005)" || jf.refresh != 1 {
		t.Fatalf("scanned %q, full scans %d", jf.scanned, jf.refresh)
	}
}

type fakeND struct {
	version string
	admin   bool
	targets []string
}

func (f *fakeND) server(t *testing.T) *httptest.Server {
	reply := func(w http.ResponseWriter, body string) {
		w.Write([]byte(`{"subsonic-response":{"status":"ok","type":"navidrome","serverVersion":"` + f.version + `"` + body + `}}`))
	}
	fail := func(w http.ResponseWriter, code int) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","type":"navidrome","serverVersion":"` + f.version + `","error":{"code":` + strconv.Itoa(code) + `,"message":"no"}}}`))
	}
	authed := func(h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("apiKey") != "key1" {
				fail(w, 44)
				return
			}
			h(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/ping.view", func(w http.ResponseWriter, r *http.Request) { fail(w, 10) })
	mux.HandleFunc("GET /rest/tokenInfo.view", authed(func(w http.ResponseWriter, r *http.Request) {
		reply(w, `,"tokenInfo":{"username":"alex"}`)
	}))
	mux.HandleFunc("GET /rest/getUser.view", authed(func(w http.ResponseWriter, r *http.Request) {
		reply(w, `,"user":{"username":"alex","adminRole":`+strconv.FormatBool(f.admin)+`}`)
	}))
	mux.HandleFunc("GET /rest/getMusicFolders.view", authed(func(w http.ResponseWriter, r *http.Request) {
		reply(w, `,"musicFolders":{"musicFolder":[{"id":1,"name":"Music"}]}`)
	}))
	mux.HandleFunc("GET /rest/startScan.view", authed(func(w http.ResponseWriter, r *http.Request) {
		if !f.admin {
			fail(w, 50)
			return
		}
		f.targets = append(f.targets, r.URL.Query()["target"]...)
		reply(w, `,"scanStatus":{"scanning":true}`)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestNavidromeIsDetected(t *testing.T) {
	srv := (&fakeND{version: "0.65.0 (abc)"}).server(t)
	s, err := detect(t, srv.URL)
	if err != nil || s.Type() != "subsonic" || s.Info.Name != "Navidrome" || s.Info.Version != "0.65.0 (abc)" {
		t.Fatalf("server = %+v, %v", s, err)
	}
}

func TestNavidromeKeyFoldersAndScan(t *testing.T) {
	ctx := context.Background()
	old := (&fakeND{version: "0.64.1 (abc)", admin: true}).server(t)
	if _, err := detectWithKey(t, old.URL, "key1").Check(ctx); !errors.Is(err, navidrome.ErrTooOld) {
		t.Fatalf("0.64 err = %v", err)
	}
	user := (&fakeND{version: "0.65.0", admin: false}).server(t)
	if _, err := detectWithKey(t, user.URL, "key1").Check(ctx); !errors.Is(err, media.ErrNotAdmin) {
		t.Fatalf("non-admin err = %v", err)
	}

	nd := &fakeND{version: "0.65.0", admin: true}
	srv := nd.server(t)
	if _, err := detectWithKey(t, srv.URL, "wrong").Check(ctx); !errors.Is(err, media.ErrBadKey) {
		t.Fatalf("wrong key err = %v", err)
	}
	s := detectWithKey(t, srv.URL, "key1")
	acc, err := s.Check(ctx)
	if err != nil || acc.Name != "alex" {
		t.Fatalf("account = %+v, %v", acc, err)
	}
	folders, err := s.Folders(ctx)
	if err != nil || len(folders) != 1 || folders[0].ID != "1" {
		t.Fatalf("folders = %+v, %v", folders, err)
	}
	if err := s.Rescan(ctx, folders[0], []string{"Band/Record (2004)", "Band/Other (2005)"}); err != nil {
		t.Fatal(err)
	}
	if len(nd.targets) != 2 || nd.targets[0] != "1:Band/Record (2004)" || nd.targets[1] != "1:Band/Other (2005)" {
		t.Fatalf("scan targets = %q", nd.targets)
	}
}

func TestNavidromeVersionCheck(t *testing.T) {
	for v, old := range map[string]bool{"0.64.1 (abc)": true, "0.65.0 (abc)": false, "0.70.2": false, "1.0.0": false, "": false} {
		if navidrome.TooOld(v) != old {
			t.Errorf("TooOld(%q) = %v", v, !old)
		}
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
