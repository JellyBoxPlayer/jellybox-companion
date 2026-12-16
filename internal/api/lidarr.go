package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/lidarr"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
)

type lidarrRequest struct {
	URL       string               `json:"url" binding:"max=2048"`
	Key       string               `json:"key" binding:"max=512"`
	Handoff   string               `json:"handoff" binding:"max=4096"`
	HandoffAs string               `json:"handoff_as" binding:"max=4096"`
	Downloads []lidarr.PathMapping `json:"downloads" binding:"max=32"`
	Disabled  bool                 `json:"disabled"`
}

func (s *Server) getLidarr(c *gin.Context) {
	c.JSON(http.StatusOK, s.app.LidarrStatus(c.Request.Context()))
}

func (s *Server) setLidarr(c *gin.Context) {
	var req lidarrRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Paste Lidarr's API key.")
		return
	}
	st, err := s.app.SetLidarr(c.Request.Context(), lidarr.Settings{
		URL: req.URL, Key: req.Key, Handoff: req.Handoff, HandoffAs: req.HandoffAs, Downloads: req.Downloads, Disabled: req.Disabled,
	})
	switch {
	case errors.Is(err, lidarr.ErrBadKey):
		fail(c, http.StatusBadRequest, "bad_key", "Lidarr didn't accept this API key. Copy it again from Settings > General in Lidarr.")
		return
	case errors.Is(err, app.ErrNoLidarrFound):
		fail(c, http.StatusBadGateway, "lidarr_not_found", "The companion couldn't find Lidarr on its own. Enter Lidarr's address, for example http://192.168.1.10:8686.")
		return
	case errors.Is(err, lidarr.ErrNotLidarr), errors.Is(err, media.ErrUnreachable):
		fail(c, http.StatusBadGateway, "lidarr_unreachable", "No Lidarr answered at this address. Check the address and port.")
		return
	case errors.Is(err, app.ErrHandoffMissing):
		fail(c, http.StatusBadRequest, "handoff_missing", "The hand-off folder doesn't exist inside the companion. Mount it and enter the path as the companion sees it.")
		return
	case errors.Is(err, app.ErrHandoffReadOnly):
		fail(c, http.StatusBadRequest, "handoff_read_only", "The companion can't write to the hand-off folder. Check its permissions.")
		return
	case errors.Is(err, app.ErrDownloadsMissing):
		fail(c, http.StatusBadRequest, "downloads_missing", sentence(err))
		return
	case err != nil:
		fail(c, http.StatusBadRequest, "bad_url", sentence(err))
		return
	}
	c.JSON(http.StatusOK, st)
}

func (s *Server) disconnectLidarr(c *gin.Context) {
	if err := s.app.DisconnectLidarr(c.Request.Context()); err != nil {
		fail(c, http.StatusInternalServerError, "internal", "The setting could not be saved.")
		return
	}
	c.Status(http.StatusNoContent)
}
