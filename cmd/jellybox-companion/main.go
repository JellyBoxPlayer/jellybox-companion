package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/api"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/devices"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/discovery"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/events"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/jobs"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/lidarr"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/backends"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/musicbrainz"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/uploads"
	"github.com/JellyBoxPlayer/jellybox-companion/web"
)

var version = "dev"

const maxUpload = 8 << 30

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "jellybox-companion:", err)
		os.Exit(1)
	}
}

func dataDirError(cfg config.Config, err error) error {
	if !errors.Is(err, fs.ErrPermission) && !strings.Contains(err.Error(), "unable to open database file") {
		return err
	}
	fix := fmt.Sprintf("Let the user running the companion (uid %d) write to %s, or set DATA_DIR to another folder.", os.Getuid(), cfg.DataDir)
	if cfg.InContainer {
		fix = fmt.Sprintf("The folder mounted at %s belongs to another user, often root because Docker created it. On the host, run `sudo chown -R %d:%d <that folder>`, or set user: in the compose file to the folder's owner. Then start the container again.", cfg.DataDir, os.Getuid(), os.Getgid())
	}
	return fmt.Errorf("can't write to %s: %w\n%s", cfg.DataDir, err, fix)
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		cfg, err := config.Load(os.Args[2:])
		if err != nil {
			return err
		}
		return resetPassword(cfg, os.Stdout)
	}
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		return err
	}
	if cfg.ShowVersion {
		fmt.Println(version)
		return nil
	}
	level := slog.LevelInfo
	if os.Getenv("DEBUG") != "" {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	for _, dir := range []string{cfg.DataDir, cfg.WorkDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return dataDirError(cfg, err)
		}
	}
	if err := runAsMusicOwner(cfg, log); err != nil {
		return err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return dataDirError(cfg, err)
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a := app.New(cfg, st, log, version, backends.All)
	a.Init(ctx)
	go a.Run(ctx)
	go a.Updates.Run(ctx)

	up, err := uploads.New(filepath.Join(cfg.WorkDir, "uploads"), maxUpload)
	if err != nil {
		return err
	}
	up.Cleanup(48 * time.Hour)
	broker := events.NewBroker()
	mbc := musicbrainz.New(version, st)
	jm := jobs.NewManager(jobs.Options{
		Store: st, Uploads: up, Prober: audio.FFprobe{Path: a.Tools().FFprobe}, Broker: broker,
		Libraries: a, FFmpeg: a.Tools().FFmpeg, WorkDir: cfg.WorkDir, Log: log, Layout: a.Layout, Convert: a.Convert, Rescan: a.Rescan, Handoff: a,
		Matcher: &match.Matcher{Source: mbc}, Covers: mbc,
	})
	if err := jm.Start(ctx, cfg.Workers); err != nil {
		return err
	}
	watcher := &lidarr.Watcher{
		Settings: a.LidarrSettings, Client: a.LidarrClient, Handled: a.LidarrHandled, Mark: a.MarkLidarrHandled, Log: log,
		Roots: lidarr.MountRoots, Missing: a.LidarrMissing, Skipped: a.LidarrSkipped,
		Sink: func(ctx context.Context, d lidarr.Download) (string, error) {
			j, err := jm.FromLidarr(ctx, jobs.LidarrOrigin{
				DownloadID: d.DownloadID, Title: d.Title, Artist: d.Artist, Album: d.Album, ReleaseID: d.ReleaseID, Tracks: d.Tracks,
			}, d.Dir)
			if err != nil {
				return "", err
			}
			return j.ID, nil
		},
	}
	go watcher.Run(ctx)

	srv, err := api.New(a, accounts.New(st), devices.New(st), jm, up, broker, web.Files())
	if err != nil {
		return err
	}
	h, err := srv.Handler()
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		return fmt.Errorf("can't use port %d: %w", cfg.Port, err)
	}
	printStartup(cfg, a, ln.Addr())
	port := ln.Addr().(*net.TCPAddr).Port
	go discovery.Serve(ctx, cfg.DiscoveryPort, log, func() discovery.Announcement {
		return discovery.Announcement{ID: a.ID(), Name: a.Name(), Port: port, Version: version}
	})

	hs := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("stopping")
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(shutdown)
	}
	return nil
}

func printStartup(cfg config.Config, a *app.App, addr net.Addr) {
	libs := a.Libraries()
	lib := "not set"
	if len(libs) > 0 {
		lib = strings.Join(libs, ", ")
	}
	status := a.ServerStatus()
	server := "none (optional)"
	if status.URL != "" {
		server = status.URL
		if !status.Reachable {
			server += " (not answering)"
		}
	}
	port := addr.(*net.TCPAddr).Port
	fmt.Fprintf(os.Stderr, "JellyBox Companion %s\n", version)
	fmt.Fprintf(os.Stderr, "  page:    http://%s:%d\n", hostForHumans(), port)
	fmt.Fprintf(os.Stderr, "  server:  %s\n", server)
	fmt.Fprintf(os.Stderr, "  music:   %s\n", lib)
	fmt.Fprintf(os.Stderr, "  data:    %s\n", cfg.DataDir)
	fmt.Fprintf(os.Stderr, "  work:    %s\n", cfg.WorkDir)
	if t := a.Tools(); t.FFmpeg == "" || t.FFprobe == "" {
		fmt.Fprintln(os.Stderr, "  ffmpeg:  NOT FOUND - install ffmpeg or set FFMPEG")
	}
	if !a.LibrariesOK() {
		fmt.Fprintf(os.Stderr, "\nOpen http://%s:%d to finish setup.\n\n", hostForHumans(), port)
	}
}

func hostForHumans() string {
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil && ipn.IP.IsPrivate() {
				return ipn.IP.String()
			}
		}
	}
	return "localhost"
}
