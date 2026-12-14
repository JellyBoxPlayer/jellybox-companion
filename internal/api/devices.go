package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/devices"
)

const pairingSecretHeader = "X-Pairing-Secret"

func bearer(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (s *Server) requireBrowser(c *gin.Context) {
	p := current(c)
	if p == nil {
		fail(c, http.StatusUnauthorized, "sign_in", "Sign in first.")
		return
	}
	if p.device != "" {
		fail(c, http.StatusForbidden, "browser_only", "Do this on the companion's page.")
		return
	}
	c.Next()
}

type pairRequest struct {
	Name string `json:"name" binding:"required,max=256"`
}

func (s *Server) startPairing(c *gin.Context) {
	var req pairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Send the device name.")
		return
	}
	r, err := s.devices.Start(req.Name)
	switch {
	case errors.Is(err, devices.ErrBadName):
		fail(c, http.StatusBadRequest, "invalid", sentence(err))
		return
	case errors.Is(err, devices.ErrBusy):
		fail(c, http.StatusTooManyRequests, "too_many", sentence(err))
		return
	case err != nil:
		fail(c, http.StatusInternalServerError, "internal", "Pairing could not start.")
		return
	}
	c.JSON(http.StatusCreated, r)
}

func (s *Server) pollPairing(c *gin.Context) {
	token, err := s.devices.Poll(c.Param("id"), c.GetHeader(pairingSecretHeader))
	switch {
	case err != nil:
		fail(c, http.StatusGone, "expired", "The code has expired. Start pairing again.")
	case token == "":
		c.JSON(http.StatusAccepted, gin.H{"status": "waiting"})
	default:
		c.JSON(http.StatusOK, gin.H{"status": "approved", "token": token})
	}
}

type codeRequest struct {
	Code string `json:"code" binding:"required,max=32"`
}

func (s *Server) lookupPairing(c *gin.Context) {
	name, err := s.devices.Lookup(c.Query("code"))
	if err != nil {
		fail(c, http.StatusNotFound, "unknown_code", sentence(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"name": name})
}

func (s *Server) approveDevice(c *gin.Context) {
	var req codeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Enter the code shown in JellyBox.")
		return
	}
	d, err := s.devices.Approve(c.Request.Context(), current(c).id, req.Code)
	switch {
	case errors.Is(err, devices.ErrUnknownCode):
		fail(c, http.StatusNotFound, "unknown_code", sentence(err))
		return
	case err != nil:
		fail(c, http.StatusInternalServerError, "internal", "The device could not be added.")
		return
	}
	c.JSON(http.StatusCreated, d)
}

func (s *Server) listDevices(c *gin.Context) {
	list, err := s.devices.List(c.Request.Context(), current(c).id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "internal", "The device list could not be read.")
		return
	}
	c.JSON(http.StatusOK, list)
}

func (s *Server) removeDevice(c *gin.Context) {
	s.forgetDevice(c, c.Param("id"))
}

func (s *Server) unpairSelf(c *gin.Context) {
	p := current(c)
	if p == nil || p.device == "" {
		fail(c, http.StatusUnauthorized, "sign_in", "This device is not paired.")
		return
	}
	s.forgetDevice(c, p.device)
}

func (s *Server) forgetDevice(c *gin.Context, id string) {
	err := s.devices.Remove(c.Request.Context(), current(c).id, id)
	switch {
	case errors.Is(err, devices.ErrNotFound):
		fail(c, http.StatusNotFound, "not_found", "Device not found.")
	case err != nil:
		fail(c, http.StatusInternalServerError, "internal", "The device could not be removed.")
	default:
		c.Status(http.StatusNoContent)
	}
}
