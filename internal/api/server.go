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
	"github.com/tus/tusd/v2/pkg/handler"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/app"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/devices"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/events"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/jobs"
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
	devices  *devices.Service
	jobs     *jobs.Manager
	uploads  *uploads.Store
	broker   *events.Broker
	web      fs.FS
	tus      *handler.Handler
}

func New(a *app.App, acc *accounts.Service, dev *devices.Service, jm *jobs.Manager, up *uploads.Store, broker *events.Broker, web fs.FS) (*Server, error) {
	tus, err := up.Handler(uploadsPath)
	if err != nil {
		return nil, err
	}
	return &Server{app: a, accounts: acc, devices: dev, jobs: jm, uploads: up, broker: broker, web: web, tus: tus}, nil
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

	pairLimit := authLimiter()
	v1.POST("/pair", pairLimit, s.startPairing)
	v1.GET("/pair/:id", s.pollPairing)
	v1.DELETE("/device", s.unpairSelf)
	dev := v1.Group("/devices", s.requireBrowser)
	dev.GET("", s.listDevices)
	dev.GET("/lookup", pairLimit, s.lookupPairing)
	dev.POST("", pairLimit, s.approveDevice)
	dev.DELETE("/:id", s.removeDevice)

	setup := v1.Group("/setup", s.requireOwner)
	setup.POST("/server", s.setServer)
	setup.DELETE("/server", s.disconnectServer)
	setup.PUT("/server/folder", s.setServerFolder)
	setup.GET("", s.setupStatus)
	setup.POST("/check", s.checkFolder)
	setup.PUT("/libraries", s.setLibraries)
	setup.GET("/browse", s.browse)
	setup.GET("/layout", s.getLayout)
	setup.PUT("/layout", s.setLayout)
	setup.POST("/layout/preview", s.previewLayout)
	setup.GET("/convert", s.getConvert)
	setup.PUT("/convert", s.setConvert)
	setup.GET("/lidarr", s.getLidarr)
	setup.PUT("/lidarr", s.setLidarr)
	setup.DELETE("/lidarr", s.disconnectLidarr)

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
	imp.PUT("/jobs/:id/albums/:index/single", s.setSingle)
	imp.GET("/jobs/:id/albums/:index/cover", s.albumCover)
	imp.GET("/events", s.events)

	r.NoRoute(s.static)
	return r, nil
}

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
	m := c.Request.Method
	if p := current(c); p != nil && p.device != "" {
		c.Next()
		return
	}
	if m != http.MethodGet && m != http.MethodHead && c.GetHeader(csrfHeader) != "1" {
		_, signedIn := c.Get(principalKey)
		if signedIn || (m == http.MethodPost && c.GetHeader("Origin") != "") {
			fail(c, http.StatusForbidden, "csrf", "Missing request header.")
			return
		}
	}
	c.Next()
}
