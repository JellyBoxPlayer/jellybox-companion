package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/convert"
)

func (s *Server) getConvert(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"settings": s.app.Convert(), "codecs": convert.Codecs, "bitrates": convert.LossyBitrates})
}

type ruleRequest struct {
	Codec   string `json:"codec" binding:"required,max=16"`
	Quality string `json:"quality" binding:"max=16"`
}

type convertRequest struct {
	Lossless ruleRequest `json:"lossless" binding:"required"`
	Lossy    ruleRequest `json:"lossy" binding:"required"`
}

func (s *Server) setConvert(c *gin.Context) {
	var req convertRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Pick a format.")
		return
	}
	saved, err := s.app.SetConvert(c.Request.Context(), convert.Settings{
		Lossless: convert.Rule{Codec: req.Lossless.Codec, Quality: req.Lossless.Quality},
		Lossy:    convert.Rule{Codec: req.Lossy.Codec, Quality: req.Lossy.Quality},
	})
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid", sentence(err))
		return
	}
	go s.jobs.RefreshAll(context.Background())
	c.JSON(http.StatusOK, gin.H{"settings": saved})
}
