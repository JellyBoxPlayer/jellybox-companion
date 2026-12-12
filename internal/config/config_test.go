package config

import (
	"path/filepath"
	"testing"
)

func clearEnv(t *testing.T) {
	for _, k := range []string{"LIBRARY", "PORT", "DISCOVERY_PORT", "DATA_DIR", "WORK_DIR", "WORKERS", "FFMPEG"} {
		t.Setenv(k, "")
	}
}

func TestLibraryFromEnvIsSplitLikePath(t *testing.T) {
	clearEnv(t)
	sep := string(filepath.ListSeparator)
	t.Setenv("LIBRARY", "/music"+sep+" /more/music/ "+sep+"/music")
	t.Setenv("DATA_DIR", t.TempDir())
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Libraries) != 2 || cfg.Libraries[0] != "/music" || cfg.Libraries[1] != "/more/music" {
		t.Fatalf("libraries = %q", cfg.Libraries)
	}
	if !cfg.LibraryFromEnv {
		t.Fatal("expected LibraryFromEnv")
	}
}

func TestLibraryFlagWinsOverEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("LIBRARY", "/env")
	t.Setenv("DATA_DIR", t.TempDir())
	cfg, err := Load([]string{"--library", "/a", "--library", "/b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Libraries) != 2 || cfg.Libraries[0] != "/a" || cfg.Libraries[1] != "/b" {
		t.Fatalf("libraries = %q", cfg.Libraries)
	}
}

func TestNoLibraryIsNotAnError(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATA_DIR", t.TempDir())
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Libraries) != 0 || cfg.LibraryFromEnv {
		t.Fatalf("unexpected libraries %q", cfg.Libraries)
	}
}

func TestWorkDirDefaultsUnderDataDir(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.WorkDir != filepath.Join(dir, "work") {
		t.Fatalf("work dir = %s", cfg.WorkDir)
	}
}

func TestBadValues(t *testing.T) {
	for _, kv := range [][2]string{{"WORKERS", "0"}, {"DISCOVERY_PORT", "abc"}, {"DISCOVERY_PORT", "70000"}} {
		clearEnv(t)
		t.Setenv("DATA_DIR", t.TempDir())
		t.Setenv(kv[0], kv[1])
		if _, err := Load(nil); err == nil {
			t.Errorf("expected an error for %s=%s", kv[0], kv[1])
		}
	}
}

func TestDefaultDataDir(t *testing.T) {
	cases := []struct {
		goos string
		env  map[string]string
		want string
	}{
		{"linux", map[string]string{"HOME": "/home/a"}, "/home/a/.local/share/jellybox-companion"},
		{"linux", map[string]string{"HOME": "/home/a", "XDG_DATA_HOME": "/xdg"}, "/xdg/jellybox-companion"},
		{"linux", map[string]string{"HOME": "/home/a", "STATE_DIRECTORY": "/var/lib/jellybox-companion"}, "/var/lib/jellybox-companion"},
		{"darwin", map[string]string{"HOME": "/Users/a"}, "/Users/a/Library/Application Support/JellyBox Companion"},
		{"windows", map[string]string{"LOCALAPPDATA": "C:/Users/a/AppData/Local"}, filepath.Join("C:/Users/a/AppData/Local", "JellyBox Companion")},
	}
	for _, c := range cases {
		got, err := DefaultDataDir(func(k string) string { return c.env[k] }, c.goos)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s %v: got %s, want %s", c.goos, c.env, got, c.want)
		}
	}
}

func TestPortMustBeAPortNumber(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATA_DIR", t.TempDir())
	for _, p := range []string{"0", "70000"} {
		if _, err := Load([]string{"--port", p}); err == nil {
			t.Fatalf("port %s accepted", p)
		}
	}
	t.Setenv("PORT", "8080")
	cfg, err := Load(nil)
	if err != nil || cfg.Port != 8080 {
		t.Fatalf("port = %d, %v", cfg.Port, err)
	}
}
