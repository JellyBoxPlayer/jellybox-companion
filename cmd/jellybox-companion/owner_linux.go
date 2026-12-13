package main

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
)

func runAsMusicOwner(cfg config.Config, log *slog.Logger) error {
	if !cfg.InContainer || os.Getuid() != 0 || len(cfg.Libraries) == 0 {
		return nil
	}
	uid, gid, ok := ownerOf(cfg.Libraries[0])
	if !ok || uid == 0 {
		return nil
	}
	for _, dir := range []string{cfg.DataDir, cfg.WorkDir} {
		if err := chownTree(dir, uid, gid); err != nil {
			return fmt.Errorf("can't hand %s to %d:%d, the owner of %s: %w", dir, uid, gid, cfg.Libraries[0], err)
		}
	}
	if err := syscall.Setgroups(nil); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	if err := syscall.Setuid(uid); err != nil {
		return err
	}
	log.Info("running as the owner of the music folder", "user", fmt.Sprintf("%d:%d", uid, gid), "folder", cfg.Libraries[0])
	return nil
}

func ownerOf(path string) (uid, gid int, ok bool) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, 0, false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return int(sys.Uid), int(sys.Gid), true
}

func chownTree(root string, uid, gid int) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if u, g, ok := ownerOf(path); ok && u == uid && g == gid {
			return nil
		}
		return os.Lchown(path, uid, gid)
	})
}
