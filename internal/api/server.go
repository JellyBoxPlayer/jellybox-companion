package api

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/jellydator/ttlcache/v3"
	"github.com/tus/tusd/v2/pkg/handler"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/events"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/jobs"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/uploads"
)

const (
	sessionName = "jbx_companion"
	csrfHeader  = "X-Jellybox-Companion"
	sessionTTL  = 30 * 24 * time.Hour
	uploadsPath = "/api/v1/uploads/"
)

type Server struct {
	app      *app.App
	accounts *accounts.Service
	jobs     *jobs.Manager
	uploads  *uploads.Store
	broker   *events.Broker
	web      fs.FS
	tokens   *ttlcache.Cache[string, media.User]
	tus      *handler.Handler
}

func New(a *app.App, acc *accounts.Service, jm *jobs.Manager, up *uploads.Store, broker *events.Broker, web fs.FS) (*Server, error) {
	tus, err := up.Handler(uploadsPath)
	if err != nil {
		return nil, err
	}
	s := &Server{
		app: a, accounts: acc, jobs: jm, uploads: up, broker: broker, web: web, tus: tus,
		tokens: ttlcache.New(ttlcache.WithTTL[string, media.User](5 * time.Minute)),
	}
	return s, nil
}

func (s *Server) Handler() (http.Handler, error) {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), requestLog(s.app))

	key, err := sessionKey(s.app.Cfg.DataDir)
	if err != nil {
		return nil, err
	}
	store := cookie.NewStore(key[:32], key[32:])
	store.Options(sessions.Options{Path: "/", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode})
	r.Use(sessions.Sessions(sessionName, store))

	v1 := r.Group("/api/v1")
	v1.Use(s.identify, csrf)
	v1.GET("/info", s.info)
	v1.POST("/signup", authLimiter(), s.signup)
	v1.POST("/session", authLimiter(), s.login)
	v1.GET("/session", s.requireUser, s.session)
	v1.DELETE("/session", s.logout)

	setup := v1.Group("/setup", s.requireOwner)
	setup.POST("/server", s.setServer)
	setup.DELETE("/server", s.disconnectServer)
	setup.GET("", s.setupStatus)
	setup.POST("/check", s.checkFolder)
	setup.PUT("/libraries", s.setLibraries)
	setup.GET("/browse", s.browse)
	setup.GET("/layout", s.getLayout)
	setup.PUT("/layout", s.setLayout)
	setup.POST("/layout/preview", s.previewLayout)
	setup.GET("/convert", s.getConvert)
	setup.PUT("/convert", s.setConvert)

	imp := v1.Group("", s.requireImporter)
	imp.Any("/uploads/*path", s.upload)
	imp.POST("/jobs", s.createJob)
	imp.GET("/jobs", s.listJobs)
	imp.GET("/jobs/:id", s.getJob)
	imp.DELETE("/jobs/:id", s.deleteJob)
	imp.POST("/jobs/:id/albums/:index/add", s.addAlbum)
	imp.POST("/jobs/:id/albums/:index/match", s.matchAlbum)
	imp.PUT("/jobs/:id/albums/:index/edits", s.editAlbum)
	imp.DELETE("/jobs/:id/albums/:index/edits", s.resetEdits)
	imp.POST("/jobs/:id/albums/:index/encoding", s.setEncoding)
	imp.POST("/jobs/:id/albums/:index/skip", s.skipAlbum)
	imp.GET("/jobs/:id/albums/:index/cover", s.albumCover)
	imp.GET("/events", s.events)

	r.NoRoute(s.static)
	return r, nil
}

func (s *Server) Close() {
	s.tokens.Stop()
}

func (s *Server) StartCache() { go s.tokens.Start() }

func sessionKey(dataDir string) ([]byte, error) {
	path := filepath.Join(dataDir, "session.key")
	if b, err := os.ReadFile(path); err == nil && len(b) == 64 {
		return b, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	b := make([]byte, 64)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return nil, err
	}
	return b, nil
}

func requestLog(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if strings.HasPrefix(c.Request.URL.Path, "/api/") && c.Request.URL.Path != "/api/v1/events" {
			a.Log.Debug("request", "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(), "took", time.Since(start))
		}
	}
}

type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

func fail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, apiError{Error: msg, Code: code})
}

func sentence(err error) string {
	msg := err.Error()
	if msg != "" {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	return msg + "."
}

func csrf(c *gin.Context) {
	p, _ := c.Get(principalKey)
	if pr, ok := p.(*principal); ok && pr.viaCookie && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.GetHeader(csrfHeader) != "1" {
		fail(c, http.StatusForbidden, "csrf", "Missing request header.")
		return
	}
	if p == nil && c.Request.Method == http.MethodPost && c.GetHeader(csrfHeader) != "1" && c.GetHeader("Origin") != "" {
		fail(c, http.StatusForbidden, "csrf", "Missing request header.")
		return
	}
	c.Next()
}
