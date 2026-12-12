package backends

import (
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/emby"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/jellyfin"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/navidrome"
)

var All = []media.Factory{
	jellyfin.New,
	emby.New,
	navidrome.New,
}
