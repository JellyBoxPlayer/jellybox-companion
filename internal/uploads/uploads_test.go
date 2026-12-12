package uploads

import (
	"testing"

	"github.com/tus/tusd/v2/pkg/handler"
)

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"Album/01.flac":        "Album/01.flac",
		"../../etc/passwd":     "etc/passwd",
		`C:\Users\a\x.flac`:    "C:/Users/a/x.flac",
		"/abs/path/a.cue":      "abs/path/a.cue",
		"":                     "upload",
		"a/./b/../c.flac":      "a/c.flac",
		" spaced / name.flac ": "spaced/name.flac",
	} {
		if got := SafeName(handler.MetaData{"relativePath": in}); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := SafeName(handler.MetaData{"filename": "x.zip"}); got != "x.zip" {
		t.Errorf("filename fallback = %q", got)
	}
}
