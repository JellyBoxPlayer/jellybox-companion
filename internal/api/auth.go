package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/ulule/limiter/v3"
	mgin "github.com/ulule/limiter/v3/drivers/middleware/gin"
	"github.com/ulule/limiter/v3/drivers/store/memory"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

const (
	principalKey = "principal"
	sessionUser  = "uid"
	sessionEpoch = "epoch"
	sessionSeen  = "seen"
)

var sessionRenewAfter = time.Hour

type principal struct {
	id     string
	name   string
	admin  bool
	device string
	label  string
}

func (s *Server) identify(c *gin.Context) {
	if token := bearer(c); token != "" {
		s.identifyDevice(c, token)
		return
	}
	sess := sessions.Default(c)
	if uid, ok := sess.Get(sessionUser).(string); ok && uid != "" {
		u, err := s.accounts.Get(c.Request.Context(), uid)
		epoch, _ := sess.Get(sessionEpoch).(int)
		if err == nil && epoch != u.Epoch {
			err = store.ErrNotFound
		}
		if err == nil {
			renewSession(sess)
			c.Set(principalKey, &principal{id: u.ID, name: u.Username, admin: u.Admin})
			c.Next()
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			sess.Clear()
			sess.Save()
		}
	}
	c.Next()
}

func (s *Server) identifyDevice(c *gin.Context, token string) {
	ctx := c.Request.Context()
	d, err := s.devices.Authenticate(ctx, token)
	if err == nil {
		var u accounts.User
		if u, err = s.accounts.Get(ctx, d.UserID); err == nil {
			c.Set(principalKey, &principal{id: u.ID, name: u.Username, admin: u.Admin, device: d.ID, label: d.Name})
		}
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusInternalServerError, "internal", "The companion's database could not be read.")
		return
	}
	c.Next()
}

func current(c *gin.Context) *principal {
	p, _ := c.Get(principalKey)
	pr, _ := p.(*principal)
	return pr
}

func (s *Server) requireUser(c *gin.Context) {
	if current(c) == nil {
		fail(c, http.StatusUnauthorized, "sign_in", "Sign in first.")
		return
	}
	c.Next()
}

func (s *Server) requireOwner(c *gin.Context) {
	p := current(c)
	if p == nil {
		fail(c, http.StatusUnauthorized, "sign_in", "Sign in first.")
		return
	}
	if !p.owner() || p.device != "" {
		fail(c, http.StatusForbidden, "not_owner", "Only the companion's admin can change its setup.")
		return
	}
	c.Next()
}

func (p *principal) owner() bool {
	return p != nil && p.admin
}

func (s *Server) requireImporter(c *gin.Context) {
	p := current(c)
	if p == nil {
		fail(c, http.StatusUnauthorized, "sign_in", "Sign in first.")
		return
	}
	if !s.app.LibrariesOK() {
		fail(c, http.StatusConflict, "not_set_up", "The companion needs attention before importing. Open its page to finish setup.")
		return
	}
	c.Next()
}

func authLimiter() gin.HandlerFunc {
	rate, _ := limiter.NewRateFromFormatted("10-M")
	return mgin.NewMiddleware(limiter.New(memory.NewStore(), rate), mgin.WithLimitReachedHandler(func(c *gin.Context) {
		fail(c, http.StatusTooManyRequests, "too_many", "Too many attempts. Wait a minute and try again.")
	}))
}

type credentials struct {
	Username string `json:"username" binding:"required,max=256"`
	Password string `json:"password" binding:"required,max=1024"`
}

func (s *Server) signup(c *gin.Context) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Enter a username and a password.")
		return
	}
	u, err := s.accounts.SignupFirst(c.Request.Context(), req.Username, req.Password)
	switch {
	case errors.Is(err, accounts.ErrClosed):
		fail(c, http.StatusForbidden, "signup_closed", "This companion already has an account. Sign in instead.")
		return
	case errors.Is(err, accounts.ErrBadUsername), errors.Is(err, accounts.ErrShortPassword), errors.Is(err, accounts.ErrLongPassword):
		fail(c, http.StatusBadRequest, "invalid", sentence(err))
		return
	case err != nil:
		fail(c, http.StatusInternalServerError, "internal", "The account could not be created.")
		return
	}
	s.startSession(c, u)
}

func (s *Server) login(c *gin.Context) {
	var req credentials
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Enter your username and password.")
		return
	}
	u, err := s.accounts.Authenticate(c.Request.Context(), req.Username, req.Password)
	switch {
	case errors.Is(err, accounts.ErrBadLogin):
		fail(c, http.StatusUnauthorized, "bad_login", "Wrong username or password.")
		return
	case err != nil:
		fail(c, http.StatusInternalServerError, "internal", "Signing in failed.")
		return
	}
	s.startSession(c, u)
}

func renewSession(sess sessions.Session) {
	seen, _ := sess.Get(sessionSeen).(int64)
	if time.Since(time.Unix(seen, 0)) < sessionRenewAfter {
		return
	}
	sess.Set(sessionSeen, time.Now().Unix())
	sess.Save()
}

func (s *Server) startSession(c *gin.Context, u accounts.User) {
	sess := sessions.Default(c)
	sess.Clear()
	sess.Set(sessionUser, u.ID)
	sess.Set(sessionEpoch, u.Epoch)
	sess.Set(sessionSeen, time.Now().Unix())
	if err := sess.Save(); err != nil {
		fail(c, http.StatusInternalServerError, "session", "Could not save the session.")
		return
	}
	c.JSON(http.StatusOK, (&principal{id: u.ID, name: u.Username, admin: u.Admin}).view())
}

type userView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Owner  bool   `json:"owner"`
	Device string `json:"device,omitempty"`
}

func (p *principal) view() userView {
	return userView{ID: p.id, Name: p.name, Owner: p.owner() && p.device == "", Device: p.label}
}

func (s *Server) session(c *gin.Context) {
	c.JSON(http.StatusOK, current(c).view())
}

func (s *Server) logout(c *gin.Context) {
	sess := sessions.Default(c)
	sess.Clear()
	sess.Options(sessions.Options{Path: "/", MaxAge: -1})
	sess.Save()
	c.Status(http.StatusNoContent)
}
