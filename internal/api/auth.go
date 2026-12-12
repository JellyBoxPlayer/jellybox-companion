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
	"github.com/JellyBoxPlayer/jellybox-companion/internal/media"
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
	id        string
	name      string
	admin     bool
	local     bool
	token     string
	viaCookie bool
}

func serverKey(s *media.Server) string {
	return s.Type() + "|" + s.URL.String() + "|" + s.Info.ID
}

func (s *Server) identify(c *gin.Context) {
	sess := sessions.Default(c)
	if uid, ok := sess.Get(sessionUser).(string); ok && uid != "" {
		u, err := s.accounts.Get(c.Request.Context(), uid)
		epoch, _ := sess.Get(sessionEpoch).(int)
		if err == nil && epoch != u.Epoch {
			err = store.ErrNotFound
		}
		if err == nil {
			renewSession(sess)
			c.Set(principalKey, &principal{id: u.ID, name: u.Username, admin: u.Admin, local: true, viaCookie: true})
			c.Next()
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			sess.Clear()
			sess.Save()
		}
	}
	srv := s.app.Server()
	if srv == nil {
		c.Next()
		return
	}
	if token := srv.TokenFromRequest(c.Request); token != "" {
		u, err := s.validate(c, srv, token)
		switch {
		case errors.Is(err, media.ErrBadToken):
			fail(c, http.StatusUnauthorized, "bad_token", "The media server did not accept this token.")
			return
		case err != nil:
			fail(c, http.StatusBadGateway, "server_unreachable", "The media server did not answer.")
			return
		}
		c.Set(principalKey, &principal{id: "srv_" + u.ID, name: u.Name, admin: u.Admin, token: token})
	}
	c.Next()
}

func (s *Server) validate(c *gin.Context, srv *media.Server, token string) (media.User, error) {
	key := serverKey(srv) + "|" + token
	if item := s.tokens.Get(key); item != nil {
		return item.Value(), nil
	}
	u, err := srv.Validate(c.Request.Context(), token)
	if err != nil {
		return media.User{}, err
	}
	s.tokens.Set(key, u, 0)
	return u, nil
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
	if !p.owner() {
		fail(c, http.StatusForbidden, "not_owner", "Only the companion's admin can change its setup.")
		return
	}
	c.Next()
}

func (p *principal) owner() bool {
	return p != nil && p.local && p.admin
}

func (p *principal) canImport() bool {
	return p != nil && (p.local || p.admin)
}

func (s *Server) requireImporter(c *gin.Context) {
	p := current(c)
	if p == nil {
		fail(c, http.StatusUnauthorized, "sign_in", "Sign in first.")
		return
	}
	if !p.canImport() {
		fail(c, http.StatusForbidden, "not_allowed", "Only server admins can import music.")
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
	c.JSON(http.StatusOK, (&principal{id: u.ID, name: u.Username, admin: u.Admin, local: true}).view())
}

type userView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Admin     bool   `json:"admin"`
	Owner     bool   `json:"owner"`
	CanImport bool   `json:"can_import"`
}

func (p *principal) view() userView {
	return userView{ID: p.id, Name: p.name, Admin: p.admin, Owner: p.owner(), CanImport: p.canImport()}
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
