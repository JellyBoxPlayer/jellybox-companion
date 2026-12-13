//go:build !linux

package main

import (
	"log/slog"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
)

func runAsMusicOwner(config.Config, *slog.Logger) error { return nil }
