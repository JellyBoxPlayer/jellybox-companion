package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/library"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media/navidrome"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/update"
)

type infoView struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Version   string           `json:"version"`
	Server    app.ServerStatus `json:"server"`
	Step      string           `json:"step"`
	User      *userView        `json:"user"`
	CanImport bool             `json:"can_import"`
	Reason    string           `json:"reason,omitempty"`
	Tools     map[string]bool  `json:"tools"`
	Install   string           `json:"install"`
	Libraries []string         `json:"libraries,omitempty"`
	Update    *update.Release  `json:"update,omitempty"`
}

func (s *Server) info(c *gin.Context) {
	p := current(c)
	v := infoView{ID: s.app.ID(), Name: s.app.Name(), Version: s.app.Version, Server: s.app.ServerStatus(), Install: s.install()}
	tools := s.app.Tools()
	v.Tools = map[string]bool{"ffmpeg": tools.FFmpeg != "", "ffprobe": tools.FFprobe != ""}
	if p == nil {
		v.Server = app.ServerStatus{Configured: v.Server.Configured, Reachable: v.Server.Reachable, Type: v.Server.Type}
	} else {
		u := p.view()
		v.User = &u
		if p.owner() {
			v.Update = s.app.Updates.Available()
		}
	}
	needsSignup, err := s.accounts.NeedsSignup(c.Request.Context())
	if err != nil {
		fail(c, http.StatusInternalServerError, "internal", "The companion's database could not be read.")
		return
	}
	switch {
	case needsSignup:
		v.Step, v.Reason = "signup", "not_set_up"
	case p == nil:
		v.Step, v.Reason = "login", "sign_in"
	case !s.app.LibrariesOK() || !v.Tools["ffprobe"]:
		v.Step, v.Reason = "library", "not_set_up"
	default:
		v.CanImport = true
		v.Libraries = s.app.Libraries()
	}
	c.JSON(http.StatusOK, v)
}

type serverRequest struct {
	URL string `json:"url" binding:"required,max=2048"`
	Key string `json:"key" binding:"required,max=512"`
}

func (s *Server) setServer(c *gin.Context) {
	var req serverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Enter the server address and an API key.")
		return
	}
	srv, err := s.app.SetServer(c.Request.Context(), req.URL, req.Key)
	switch {
	case errors.Is(err, media.ErrBadKey):
		fail(c, http.StatusBadRequest, "bad_key", "The server didn't accept this API key. Check that it's copied in full and hasn't been revoked.")
		return
	case errors.Is(err, media.ErrNotAdmin):
		fail(c, http.StatusBadRequest, "not_admin", "This API key belongs to a user who isn't an admin. Only admins can start scans, so create the key on an admin account.")
		return
	case errors.Is(err, navidrome.ErrTooOld):
		fail(c, http.StatusBadRequest, "too_old", "This Navidrome is too old for API keys. Update to 0.65 or newer.")
		return
	case errors.Is(err, media.ErrUnreachable):
		fail(c, http.StatusBadGateway, "server_unreachable", "No Jellyfin, Emby or Navidrome server answered at this address. Check the address and port.")
		return
	case err != nil:
		fail(c, http.StatusBadRequest, "bad_url", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"type": srv.Type(), "name": srv.Info.Name, "version": srv.Info.Version})
}

func (s *Server) disconnectServer(c *gin.Context) {
	if err := s.app.DisconnectServer(c.Request.Context()); err != nil {
		fail(c, http.StatusInternalServerError, "internal", "The setting could not be saved.")
		return
	}
	c.Status(http.StatusNoContent)
}

type serverFolderRequest struct {
	Library string `json:"library" binding:"required,max=4096"`
	Folder  string `json:"folder" binding:"max=4096"`
}

func (s *Server) setServerFolder(c *gin.Context) {
	var req serverFolderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Pick a music folder and a server folder.")
		return
	}
	if err := s.app.SetServerFolder(c.Request.Context(), req.Library, req.Folder); err != nil {
		fail(c, http.StatusBadRequest, "bad_folder", sentence(err))
		return
	}
	c.JSON(http.StatusOK, s.app.ServerStatus())
}

func (s *Server) install() string {
	if s.app.Cfg.InContainer {
		return "docker"
	}
	return "binary"
}

type setupView struct {
	Install   string           `json:"install"`
	FromStart bool             `json:"from_start"`
	Libraries []library.Result `json:"libraries"`
	Tools     app.Tools        `json:"tools"`
}

func (s *Server) setupStatus(c *gin.Context) {
	c.JSON(http.StatusOK, setupView{
		Install: s.install(), FromStart: s.app.Cfg.LibraryFromEnv, Libraries: s.app.RecheckLibraries(),
		Tools: s.app.Tools(),
	})
}

type checkRequest struct {
	Path string `json:"path" binding:"required,max=4096"`
}

func (s *Server) checkFolder(c *gin.Context) {
	var req checkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Send a folder path.")
		return
	}
	c.JSON(http.StatusOK, s.app.CheckPath(req.Path))
}

type librariesRequest struct {
	Paths []string `json:"paths" binding:"required,min=1,max=16,dive,required,max=4096"`
}

func (s *Server) setLibraries(c *gin.Context) {
	var req librariesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Pick at least one music folder.")
		return
	}
	results, err := s.app.SetLibraries(c.Request.Context(), req.Paths)
	switch {
	case errors.Is(err, app.ErrSetByStart):
		fail(c, http.StatusConflict, "set_by_start", "The music folder was set when the companion was started (LIBRARY). Change it there.")
		return
	case err != nil:
		fail(c, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	saved := true
	for _, r := range results {
		saved = saved && r.OK
	}
	c.JSON(http.StatusOK, gin.H{"saved": saved, "results": results})
}

type browseView struct {
	Path   string   `json:"path"`
	Parent string   `json:"parent,omitempty"`
	Dirs   []string `json:"dirs"`
}

func (s *Server) browse(c *gin.Context) {
	p := strings.TrimSpace(c.Query("path"))
	if p == "" {
		c.JSON(http.StatusOK, browseView{Path: "", Dirs: roots()})
		return
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		fail(c, http.StatusBadRequest, "bad_path", "Use a full path.")
		return
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		fail(c, http.StatusBadRequest, "unreadable", "This folder can't be opened.")
		return
	}
	v := browseView{Path: p, Dirs: []string{}}
	if parent := filepath.Dir(p); parent != p {
		v.Parent = parent
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			v.Dirs = append(v.Dirs, e.Name())
		} else if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(p, e.Name())); err == nil && st.IsDir() {
				v.Dirs = append(v.Dirs, e.Name())
			}
		}
	}
	sort.Slice(v.Dirs, func(i, j int) bool { return strings.ToLower(v.Dirs[i]) < strings.ToLower(v.Dirs[j]) })
	c.JSON(http.StatusOK, v)
}

func roots() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var out []string
	for d := 'A'; d <= 'Z'; d++ {
		root := string(d) + `:\`
		if _, err := os.Stat(root); err == nil {
			out = append(out, root)
		}
	}
	return out
}
