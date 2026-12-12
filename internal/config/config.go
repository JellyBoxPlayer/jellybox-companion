package config

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/peterbourgon/ff/v3"
)

const (
	appDir      = "jellybox-companion"
	appDirTitle = "JellyBox Companion"
)

type Config struct {
	Libraries      []string
	LibraryFromEnv bool
	Port           int
	DiscoveryPort  int
	DataDir        string
	WorkDir        string
	Workers        int
	FFmpeg         string
	InContainer    bool
	ShowVersion    bool
	Args           []string
}

type pathList []string

func (l *pathList) String() string { return strings.Join(*l, string(os.PathListSeparator)) }

func (l *pathList) Set(v string) error {
	*l = append(*l, filepath.SplitList(v)...)
	return nil
}

func Load(args []string) (Config, error) {
	var cfg Config
	var libs pathList
	fs := flag.NewFlagSet("jellybox-companion", flag.ContinueOnError)
	fs.Var(&libs, "library", "music folder to import into; repeat the flag or separate folders like PATH (LIBRARY)")
	fs.IntVar(&cfg.Port, "port", 4550, "port of the page and API (PORT)")
	fs.IntVar(&cfg.DiscoveryPort, "discovery-port", 7361, "UDP port JellyBox finds the companion on; 0 turns it off (DISCOVERY_PORT)")
	fs.StringVar(&cfg.DataDir, "data-dir", "", "database, settings and work files (DATA_DIR)")
	fs.StringVar(&cfg.WorkDir, "work-dir", "", "uploads and conversion; defaults to DATA_DIR/work (WORK_DIR)")
	fs.IntVar(&cfg.Workers, "workers", 1, "jobs processed at the same time (WORKERS)")
	fs.StringVar(&cfg.FFmpeg, "ffmpeg", "", "path to ffmpeg; found on PATH when empty (FFMPEG)")
	fs.BoolVar(&cfg.ShowVersion, "version", false, "print the version and exit")
	if err := ff.Parse(fs, args, ff.WithEnvVars()); err != nil {
		return Config{}, err
	}

	cfg.Args = fs.Args()
	cfg.Libraries = cleanPaths(libs)
	cfg.LibraryFromEnv = len(cfg.Libraries) > 0
	cfg.InContainer = InContainer()

	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("PORT must be a port number, not %d", cfg.Port)
	}
	if cfg.DiscoveryPort < 0 || cfg.DiscoveryPort > 65535 {
		return Config{}, fmt.Errorf("DISCOVERY_PORT must be a port number, not %d", cfg.DiscoveryPort)
	}
	if cfg.Workers < 1 {
		return Config{}, fmt.Errorf("WORKERS must be 1 or more, not %d", cfg.Workers)
	}

	var err error
	if cfg.DataDir == "" {
		if cfg.DataDir, err = DefaultDataDir(os.Getenv, runtime.GOOS); err != nil {
			return Config{}, err
		}
	}
	if cfg.DataDir, err = filepath.Abs(cfg.DataDir); err != nil {
		return Config{}, err
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Join(cfg.DataDir, "work")
	}
	if cfg.WorkDir, err = filepath.Abs(cfg.WorkDir); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func DefaultDataDir(env func(string) string, goos string) (string, error) {
	if v := env("STATE_DIRECTORY"); v != "" {
		return filepath.SplitList(v)[0], nil
	}
	home := env("HOME")
	switch goos {
	case "windows":
		if v := env("LOCALAPPDATA"); v != "" {
			return filepath.Join(v, appDirTitle), nil
		}
		if v := env("USERPROFILE"); v != "" {
			return filepath.Join(v, "AppData", "Local", appDirTitle), nil
		}
	case "darwin":
		if home != "" {
			return filepath.Join(home, "Library", "Application Support", appDirTitle), nil
		}
	default:
		if v := env("XDG_DATA_HOME"); v != "" && filepath.IsAbs(v) {
			return filepath.Join(v, appDir), nil
		}
		if home != "" {
			return filepath.Join(home, ".local", "share", appDir), nil
		}
	}
	return "", errors.New("could not find a folder for the companion's data; set DATA_DIR")
}

func InContainer() bool {
	if os.Getenv("JELLYBOX_CONTAINER") != "" {
		return true
	}
	for _, p := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func cleanPaths(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}
