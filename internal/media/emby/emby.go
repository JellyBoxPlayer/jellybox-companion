package emby

import (
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/jellyfin"
)

const Type = "emby"

func New(c *media.Client) media.Backend {
	return jellyfin.NewVariant(c, Type, func(product string) bool { return strings.Contains(product, "Emby") })
}
