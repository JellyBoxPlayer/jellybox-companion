package api

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/jobs"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/match"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/uploads"
)

func (s *Server) upload(c *gin.Context) {
	p := current(c)
	id := strings.Trim(c.Param("path"), "/")
	if id != "" && c.Request.Method != http.MethodPost {
		if err := s.uploads.CheckOwner(id, p.id); err != nil {
			fail(c, http.StatusNotFound, "not_found", "Upload not found.")
			return
		}
	}
	c.Request = c.Request.WithContext(uploads.WithOwner(c.Request.Context(), p.id))
	http.StripPrefix(uploadsPath, s.tus).ServeHTTP(relativeLocation{c.Writer}, c.Request)
}

type relativeLocation struct {
	http.ResponseWriter
}

func (w relativeLocation) WriteHeader(status int) {
	if u, err := url.Parse(w.Header().Get("Location")); err == nil && u.Host != "" {
		w.Header().Set("Location", u.EscapedPath())
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w relativeLocation) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

type createJobRequest struct {
	Uploads []string `json:"uploads" binding:"required,min=1,max=5000,dive,required,max=128"`
}

func (s *Server) createJob(c *gin.Context) {
	p := current(c)
	var req createJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Send the ids of the finished uploads.")
		return
	}
	j, err := s.jobs.Create(c.Request.Context(), p.id, p.name, req.Uploads)
	switch {
	case errors.Is(err, uploads.ErrNotFound), errors.Is(err, uploads.ErrNotYours):
		fail(c, http.StatusNotFound, "upload_not_found", "One of the uploads was not found. Upload the files again.")
		return
	case errors.Is(err, uploads.ErrIncomplete):
		fail(c, http.StatusConflict, "upload_incomplete", "One of the uploads hasn't finished yet.")
		return
	case err != nil:
		fail(c, http.StatusInternalServerError, "internal", "The job could not be created.")
		return
	}
	c.JSON(http.StatusCreated, j)
}

func (s *Server) listJobs(c *gin.Context) {
	p := current(c)
	owner := p.id
	withLidarr := p.admin && p.device == ""
	if p.admin && c.Query("all") == "1" || withLidarr {
		owner = ""
	}
	list, err := s.jobs.List(c.Request.Context(), owner)
	if err != nil {
		fail(c, http.StatusInternalServerError, "internal", "Jobs could not be loaded.")
		return
	}
	if withLidarr && c.Query("all") != "1" {
		mine := make([]*jobs.Job, 0, len(list))
		for _, j := range list {
			if j.Owner == p.id || j.Owner == jobs.LidarrOwner {
				mine = append(mine, j)
			}
		}
		list = mine
	}
	c.JSON(http.StatusOK, list)
}

func (s *Server) visibleJob(c *gin.Context) *jobs.Job {
	j, err := s.jobs.Get(c.Request.Context(), c.Param("id"))
	p := current(c)
	if err != nil || (j.Owner != p.id && !p.admin) {
		fail(c, http.StatusNotFound, "not_found", "Job not found.")
		return nil
	}
	return j
}

func (s *Server) getJob(c *gin.Context) {
	if j := s.visibleJob(c); j != nil {
		c.JSON(http.StatusOK, j)
	}
}

func (s *Server) deleteJob(c *gin.Context) {
	j := s.visibleJob(c)
	if j == nil {
		return
	}
	if err := s.jobs.Delete(c.Request.Context(), j.ID); err != nil {
		fail(c, http.StatusInternalServerError, "internal", "The job could not be removed.")
		return
	}
	c.Status(http.StatusNoContent)
}

type albumError struct {
	err    error
	status int
	code   string
	msg    string
}

var albumErrors = []albumError{
	{jobs.ErrNotFound, http.StatusNotFound, "not_found", "Album not found."},
	{jobs.ErrNoAlbum, http.StatusNotFound, "not_found", "Album not found."},
	{jobs.ErrAdded, http.StatusConflict, "added", "This album is already in your music folder."},
	{jobs.ErrBusy, http.StatusConflict, "busy", "This album is already being added."},
	{jobs.ErrNotEditable, http.StatusConflict, "busy", "This album is being added right now and can't be changed."},
	{jobs.ErrNoLibrary, http.StatusConflict, "not_set_up", "No music folder is set. Open the companion's page to finish setup."},
	{jobs.ErrDuplicate, http.StatusConflict, "duplicate", "This album is already in your music folder. Choose whether to replace it or add another copy."},
	{jobs.ErrMatching, http.StatusConflict, "matching", "The album is still being looked up on MusicBrainz. Wait a few seconds."},
	{jobs.ErrNotALibrary, http.StatusBadRequest, "bad_library", "That folder is not one of the companion's music folders."},
	{match.ErrNotARelease, http.StatusBadRequest, "bad_release", "Paste a link to a MusicBrainz release, like https://musicbrainz.org/release/…"},
}

func albumReply(c *gin.Context, status int, j *jobs.Job, err error, otherwise func(c *gin.Context, err error)) {
	if err == nil {
		c.JSON(status, j)
		return
	}
	for _, e := range albumErrors {
		if errors.Is(err, e.err) {
			fail(c, e.status, e.code, e.msg)
			return
		}
	}
	otherwise(c, err)
}

func notQueued(c *gin.Context, _ error) {
	fail(c, http.StatusInternalServerError, "internal", "The album could not be queued.")
}

func lookupFailed(c *gin.Context, err error) {
	if errors.Is(err, match.ErrShape) {
		fail(c, http.StatusBadRequest, "wrong_release", sentence(err)+" Pick the release that matches your files.")
		return
	}
	fail(c, http.StatusBadGateway, "musicbrainz", sentence(err))
}

func invalidChange(c *gin.Context, err error) {
	fail(c, http.StatusBadRequest, "invalid", sentence(err))
}

func (s *Server) album(c *gin.Context) (*jobs.Job, int, bool) {
	j := s.visibleJob(c)
	if j == nil {
		return nil, 0, false
	}
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 || index >= len(j.Albums) {
		fail(c, http.StatusNotFound, "not_found", "Album not found.")
		return nil, 0, false
	}
	return j, index, true
}

type addRequest struct {
	Library   string `json:"library" binding:"max=4096"`
	Duplicate string `json:"duplicate" binding:"omitempty,oneof=replace another"`
}

func (s *Server) addAlbum(c *gin.Context) {
	j, index, ok := s.album(c)
	if !ok {
		return
	}
	var req addRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, "bad_request", "Send the music folder to add the album to.")
			return
		}
	}
	updated, err := s.jobs.Add(c.Request.Context(), j.ID, index, req.Library, req.Duplicate)
	albumReply(c, http.StatusAccepted, updated, err, notQueued)
}

type matchRequest struct {
	Release string `json:"release" binding:"max=512"`
	Use     *bool  `json:"use"`
	Again   bool   `json:"again"`
}

func (s *Server) matchAlbum(c *gin.Context) {
	j, index, ok := s.album(c)
	if !ok {
		return
	}
	var req matchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Send a MusicBrainz release link, or whether to use the match.")
		return
	}
	ctx := c.Request.Context()
	var updated *jobs.Job
	var err error
	switch {
	case strings.TrimSpace(req.Release) != "":
		updated, err = s.jobs.MatchRelease(ctx, j.ID, index, req.Release)
	case req.Use != nil:
		updated, err = s.jobs.UseMatch(ctx, j.ID, index, *req.Use)
	case req.Again:
		updated, err = s.jobs.Rematch(ctx, j.ID, index)
	default:
		fail(c, http.StatusBadRequest, "bad_request", "Nothing to change.")
		return
	}
	albumReply(c, http.StatusOK, updated, err, lookupFailed)
}

type trackFields struct {
	Title  string `json:"title" binding:"max=500"`
	Artist string `json:"artist" binding:"max=500"`
}

type editRequest struct {
	Title  string        `json:"title" binding:"max=500"`
	Artist string        `json:"artist" binding:"max=500"`
	Year   string        `json:"year" binding:"max=4"`
	Genre  string        `json:"genre" binding:"max=200"`
	Tracks []trackFields `json:"tracks" binding:"max=999,dive"`
}

func (s *Server) editAlbum(c *gin.Context) {
	j, index, ok := s.album(c)
	if !ok {
		return
	}
	var req editRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Some fields are too long.")
		return
	}
	f := jobs.AlbumFields{Title: req.Title, Artist: req.Artist, Year: req.Year, Genre: req.Genre}
	for _, t := range req.Tracks {
		f.Tracks = append(f.Tracks, jobs.TrackFields(t))
	}
	updated, err := s.jobs.Edit(c.Request.Context(), j.ID, index, f)
	albumReply(c, http.StatusOK, updated, err, invalidChange)
}

func (s *Server) resetEdits(c *gin.Context) {
	if j, index, ok := s.album(c); ok {
		updated, err := s.jobs.ResetEdits(c.Request.Context(), j.ID, index)
		albumReply(c, http.StatusOK, updated, err, invalidChange)
	}
}

type encodingRequest struct {
	Encoding string `json:"encoding" binding:"required,max=64"`
}

func (s *Server) setEncoding(c *gin.Context) {
	j, index, ok := s.album(c)
	if !ok {
		return
	}
	var req encodingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Pick a text encoding.")
		return
	}
	updated, err := s.jobs.SetEncoding(c.Request.Context(), j.ID, index, req.Encoding)
	albumReply(c, http.StatusOK, updated, err, invalidChange)
}

func (s *Server) skipAlbum(c *gin.Context) {
	if j, index, ok := s.album(c); ok {
		updated, err := s.jobs.Skip(c.Request.Context(), j.ID, index)
		albumReply(c, http.StatusOK, updated, err, invalidChange)
	}
}

type singleRequest struct {
	Single *bool `json:"single" binding:"required"`
}

func (s *Server) setSingle(c *gin.Context) {
	j, index, ok := s.album(c)
	if !ok {
		return
	}
	var req singleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "bad_request", "Send whether the album is a single.")
		return
	}
	updated, err := s.jobs.SetSingle(c.Request.Context(), j.ID, index, *req.Single)
	albumReply(c, http.StatusOK, updated, err, invalidChange)
}

func (s *Server) albumCover(c *gin.Context) {
	j := s.visibleJob(c)
	if j == nil {
		return
	}
	index, _ := strconv.Atoi(c.Param("index"))
	p := s.jobs.CoverPath(j, index)
	if p == "" {
		fail(c, http.StatusNotFound, "no_cover", "This album has no cover.")
		return
	}
	c.Header("Cache-Control", "private, max-age=86400")
	c.File(p)
}

func (s *Server) events(c *gin.Context) {
	p := current(c)
	ch, stop := s.broker.Subscribe()
	defer stop()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.SSEvent("hello", gin.H{"user": p.id})
	c.Writer.Flush()
	c.Stream(func(io.Writer) bool {
		select {
		case <-c.Request.Context().Done():
			return false
		case e, ok := <-ch:
			if !ok {
				return false
			}
			if e.Owner == p.id || p.admin && p.device == "" {
				c.SSEvent(e.Type, e.Data)
			}
			return true
		case <-ping.C:
			c.SSEvent("ping", time.Now().Unix())
			return true
		}
	})
}
