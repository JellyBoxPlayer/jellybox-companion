package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/layout"
)

type presetView struct {
	layout.Preset
	Examples []layout.Example `json:"examples"`
}

type layoutView struct {
	Layout   layout.Layout    `json:"layout"`
	Presets  []presetView     `json:"presets"`
	Fields   []layout.Field   `json:"fields"`
	Examples []layout.Example `json:"examples"`
}

func (s *Server) getLayout(c *gin.Context) {
	l := s.app.Layout()
	v := layoutView{Layout: l, Fields: layout.Fields, Examples: layout.Examples(l)}
	for _, p := range layout.Presets {
		pl := l
		pl.Preset = p.ID
		v.Presets = append(v.Presets, presetView{Preset: p, Examples: layout.Examples(pl.Normalize())})
	}
	c.JSON(http.StatusOK, v)
}

type layoutRequest struct {
	Preset  string `json:"preset" binding:"max=32"`
	Folder  string `json:"folder" binding:"max=500"`
	File    string `json:"file" binding:"max=300"`
	Disc    string `json:"disc" binding:"max=16"`
	Various string `json:"various" binding:"max=200"`
}

func (r layoutRequest) layout() layout.Layout {
	return layout.Layout{Preset: r.Preset, Folder: r.Folder, File: r.File, Disc: r.Disc, Various: r.Various}.Normalize()
}

func (s *Server) previewLayout(c *gin.Context) {
	var req layoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "The templates are too long.")
		return
	}
	l := req.layout()
	if err := l.Validate(); err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": sentence(err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "examples": layout.Examples(l)})
}

func (s *Server) setLayout(c *gin.Context) {
	var req layoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "The templates are too long.")
		return
	}
	l, err := s.app.SetLayout(c.Request.Context(), req.layout())
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid", sentence(err))
		return
	}
	go s.jobs.RefreshAll(context.Background())
	c.JSON(http.StatusOK, gin.H{"layout": l, "examples": layout.Examples(l)})
}
