package update

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.3.0", "v0.2.1", true},
		{"v0.2.10", "v0.2.9", true},
		{"v1.0.0", "0.9.9", true},
		{"v0.2.1", "v0.2.1", false},
		{"v0.2.0", "v0.2.1", false},
		{"v0.3.0", "v0.3.0-rc1", true},
		{"v0.3.0", "dev", false},
		{"nonsense", "v0.2.1", false},
	}
	for _, c := range cases {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestCheckFindsNewerRelease(t *testing.T) {
	tag, pre := "v0.3.0", false
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		p := "false"
		if pre {
			p = "true"
		}
		w.Write([]byte(`{"tag_name":"` + tag + `","html_url":"https://example.com/r/` + tag + `","draft":false,"prerelease":` + p + `}`))
	}))
	defer gh.Close()
	c := New("v0.2.1", slog.New(slog.DiscardHandler))
	c.URL = gh.URL

	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := c.Available()
	if r == nil || r.Version != "0.3.0" || r.URL != "https://example.com/r/v0.3.0" {
		t.Fatalf("got %+v", r)
	}

	tag, pre = "v0.4.0-beta", true
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := c.Available(); r != nil {
		t.Fatalf("pre-release offered: %+v", r)
	}

	tag, pre = "v0.2.1", false
	c.Check(context.Background())
	if r := c.Available(); r != nil {
		t.Fatalf("same version offered: %+v", r)
	}
}
