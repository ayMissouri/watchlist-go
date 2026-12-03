package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ayMissouri/watchlist-go.git/internal/db"
	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

const (
	youtubeMaxBody        = 4 << 20
	youtubeMaxEvents      = 500 // per upload
	youtubeMaxPage        = 1000
	youtubeMaxDescription = 2000
	youtubeMaxTags        = 50
)

var (
	youtubeVideoID   = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youtubeChannelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

	// What each kind of event is about: a video, a channel, a topic or nothing.
	youtubeKinds = map[string]string{
		"watch": "video", "like": "video", "dislike": "video", "unrate": "video", "hide_video": "video",
		"subscribe": "channel", "unsubscribe": "channel", "hide_channel": "channel", "unhide_channel": "channel",
		"search": "topic", "prefer_topic": "topic", "block_topic": "topic", "clear_topic": "topic",
		"reset": "",
	}
)

// YoutubeHandler serves what the user does in YouTube mode: their history, ratings and
// subscriptions, and the events their recommendations are learned from.
type YoutubeHandler struct {
	DB *db.DB
}

// cleanYoutubeEvent checks an event from the app.
func cleanYoutubeEvent(e models.YoutubeEvent, now time.Time) (models.YoutubeEvent, error) {
	about, known := youtubeKinds[e.Kind]
	e.ClientID = strings.TrimSpace(e.ClientID)
	e.Topic = strings.TrimSpace(e.Topic)
	if e.Source == "" {
		e.Source = "awatch"
	}
	at := time.UnixMilli(e.HappenedAt)
	d := e.Details
	switch {
	case e.ClientID == "" || tooLong(e.ClientID, musicMaxFieldLen):
		return e, errors.New("client_id is required")
	case !known:
		return e, fmt.Errorf("event %s has an unknown kind", e.ClientID)
	case about == "video" && !youtubeVideoID.MatchString(e.VideoID), e.VideoID != "" && !youtubeVideoID.MatchString(e.VideoID):
		return e, fmt.Errorf("event %s needs a video_id", e.ClientID)
	case about == "channel" && !youtubeChannelID.MatchString(e.ChannelID), e.ChannelID != "" && !youtubeChannelID.MatchString(e.ChannelID):
		return e, fmt.Errorf("event %s needs a channel_id", e.ClientID)
	case about == "topic" && e.Topic == "", tooLong(e.Topic, musicMaxFieldLen):
		return e, fmt.Errorf("event %s needs a topic", e.ClientID)
	case e.Source != "awatch" && e.Source != "youtube":
		return e, fmt.Errorf("event %s has an unknown source", e.ClientID)
	case at.Before(musicPlaysSince) || at.After(now.Add(time.Hour)):
		return e, fmt.Errorf("event %s has a happened_at out of range", e.ClientID)
	case !(e.Progress >= 0 && e.Progress <= 1) || e.PositionSeconds < 0 || d.DurationSeconds < 0:
		return e, fmt.Errorf("event %s has a progress, position or duration out of range", e.ClientID)
	case tooLong(d.Title, musicMaxFieldLen) || tooLong(d.Channel, musicMaxFieldLen) || tooLong(d.ChannelAvatar, musicMaxURLLen) ||
		tooLong(d.Description, youtubeMaxDescription) || len(d.Tags) > youtubeMaxTags || tooLong(strings.Join(d.Tags, ""), youtubeMaxDescription) ||
		tooLong(e.Device, musicMaxNameLen):
		return e, fmt.Errorf("event %s has a field that is too long", e.ClientID)
	}
	// Postgres takes no NUL in text or JSONB, and one would fail the whole upload.
	raw, err := json.Marshal(e)
	if err != nil || strings.Contains(string(raw), `\u0000`) {
		return e, fmt.Errorf("event %s has a character that can't be stored", e.ClientID)
	}
	return e, nil
}

func youtubeDBError(w http.ResponseWriter, err error, what string) {
	log.Printf("youtube: %s: %v", what, err)
	jsonError(w, "could not "+what, http.StatusInternalServerError)
}

// RecordEvents godoc
// @Summary     Record YouTube events
// @Description Uploads what the user did in YouTube mode (at most 500 at a time); one that does not check out is left out. One already uploaded (the same client_id) is ignored, so retrying is safe. Kinds: watch, like, dislike, unrate, hide_video, subscribe, unsubscribe, hide_channel, unhide_channel, search, prefer_topic, block_topic, clear_topic, reset.
// @Tags        youtube
// @Accept      json
// @Param       body body models.YoutubeEventsRequest true "Events"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/youtube/events [post]
func (h *YoutubeHandler) RecordEvents(w http.ResponseWriter, r *http.Request) {
	var req models.YoutubeEventsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, youtubeMaxBody)).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.Events) > youtubeMaxEvents {
		jsonError(w, fmt.Sprintf("at most %d events per request", youtubeMaxEvents), http.StatusBadRequest)
		return
	}
	now := time.Now()
	events := make([]models.YoutubeEvent, 0, len(req.Events))
	for _, e := range req.Events {
		e, err := cleanYoutubeEvent(e, now)
		if err != nil {
			log.Printf("youtube: skipped an event: %v", err)
			continue
		}
		events = append(events, e)
	}
	if err := h.DB.AddYoutubeEvents(r.Context(), middleware.ClaimsFromCtx(r).UserID, events); err != nil {
		youtubeDBError(w, err, "record events")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Events godoc
// @Summary     YouTube events
// @Description What happened after the event `after`, oldest first, for the app to learn the user's taste from. Nothing from before the last reset. Page with the last item's id.
// @Tags        youtube
// @Produce     json
// @Param       after query int false "Only events after this id"
// @Param       limit query int false "At most this many (up to 1000)" default(1000)
// @Success     200 {object} models.YoutubeEventsResponse
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/youtube/events [get]
func (h *YoutubeHandler) Events(w http.ResponseWriter, r *http.Request) {
	after, err := queryInt(r, "after", 0)
	limit, err2 := queryInt(r, "limit", youtubeMaxPage)
	if err = errors.Join(err, err2); err != nil || limit < 1 || limit > youtubeMaxPage {
		jsonError(w, errText(err, "limit must be 1 to 1000"), http.StatusBadRequest)
		return
	}
	items, err := h.DB.ListYoutubeEvents(r.Context(), middleware.ClaimsFromCtx(r).UserID, after, int(limit))
	if err != nil {
		youtubeDBError(w, err, "fetch events")
		return
	}
	jsonOK(w, models.YoutubeEventsResponse{Items: items})
}

// Subscriptions godoc
// @Summary     YouTube subscriptions
// @Description The channels the user follows in awatch, newest first.
// @Tags        youtube
// @Produce     json
// @Success     200 {object} models.YoutubeEventsResponse
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/youtube/subscriptions [get]
func (h *YoutubeHandler) Subscriptions(w http.ResponseWriter, r *http.Request) {
	items, err := h.DB.ListYoutubeSubscriptions(r.Context(), middleware.ClaimsFromCtx(r).UserID)
	if err != nil {
		youtubeDBError(w, err, "fetch subscriptions")
		return
	}
	jsonOK(w, models.YoutubeEventsResponse{Items: items})
}

// Ratings godoc
// @Summary     YouTube ratings
// @Description The videos the user liked or disliked in awatch (the item's kind), newest first.
// @Tags        youtube
// @Produce     json
// @Success     200 {object} models.YoutubeEventsResponse
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/youtube/ratings [get]
func (h *YoutubeHandler) Ratings(w http.ResponseWriter, r *http.Request) {
	items, err := h.DB.ListYoutubeRatings(r.Context(), middleware.ClaimsFromCtx(r).UserID)
	if err != nil {
		youtubeDBError(w, err, "fetch ratings")
		return
	}
	jsonOK(w, models.YoutubeEventsResponse{Items: items})
}

// History godoc
// @Summary     YouTube watch history
// @Description Each video watched in awatch once, with where it was left, newest first. Page back with `before`, the last item's happened_at.
// @Tags        youtube
// @Produce     json
// @Param       before query int false "Only videos left before this (ms since the epoch)"
// @Param       limit  query int false "At most this many (up to 1000)" default(200)
// @Success     200 {object} models.YoutubeEventsResponse
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/youtube/history [get]
func (h *YoutubeHandler) History(w http.ResponseWriter, r *http.Request) {
	before, err := queryInt(r, "before", time.Now().Add(2*time.Hour).UnixMilli())
	limit, err2 := queryInt(r, "limit", 200)
	if err = errors.Join(err, err2); err != nil || limit < 1 || limit > youtubeMaxPage {
		jsonError(w, errText(err, "limit must be 1 to 1000"), http.StatusBadRequest)
		return
	}
	items, err := h.DB.ListYoutubeHistory(r.Context(), middleware.ClaimsFromCtx(r).UserID, before, int(limit))
	if err != nil {
		youtubeDBError(w, err, "fetch history")
		return
	}
	jsonOK(w, models.YoutubeEventsResponse{Items: items})
}

// DeleteHistory godoc
// @Summary     Clear YouTube watch history
// @Description Forgets one video's watches, or the whole history without a video id.
// @Tags        youtube
// @Param       videoId path string false "Video id"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/youtube/history/{videoId} [delete]
func (h *YoutubeHandler) DeleteHistory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "videoId")
	if id != "" && !youtubeVideoID.MatchString(id) {
		jsonError(w, "invalid video id", http.StatusBadRequest)
		return
	}
	if err := h.DB.DeleteYoutubeHistory(r.Context(), middleware.ClaimsFromCtx(r).UserID, id); err != nil {
		youtubeDBError(w, err, "clear history")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
