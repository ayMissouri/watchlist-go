package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

const (
	musicMaxPlays      = 500 // per upload
	musicMaxArtists    = 20
	musicMaxHistory    = 200
	musicMaxTop        = 50
	musicMaxPlayLength = 24 * time.Hour
)

// The pages a song can be played from (the app's MusicLibraryItem kinds, and radio).
var musicSourceKinds = []string{"", "album", "artist", "playlist", "mine", "liked", "genre", "radio"}

// musicPlaysSince is the earliest play the API takes: music mode's first release.
var musicPlaysSince = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// countsAsPlay is Last.fm's rule: half the song or four minutes, whichever comes first. A song
// of unknown length counts after 30 seconds, and one shorter than 30 seconds only when it ends.
func countsAsPlay(p models.MusicPlay) bool {
	if p.Completed {
		return true
	}
	ms, length := p.ListenedMs, int64(p.Track.DurationSeconds)*1000
	switch {
	case length == 0:
		return ms >= 30_000
	case length < 30_000:
		return false
	default:
		return ms >= min(length/2, 240_000)
	}
}

// cleanMusicPlay checks a play from the app and works out whether it counts.
func cleanMusicPlay(p models.MusicPlay, now time.Time) (models.MusicPlay, error) {
	track, err := cleanMusicTrack(p.Track)
	if err != nil {
		return p, err
	}
	p.Track = track
	p.ClientID = strings.TrimSpace(p.ClientID)
	artists := []string{}
	for _, a := range p.Artists {
		if a = strings.TrimSpace(a); a != "" && !slices.Contains(artists, a) {
			artists = append(artists, a)
		}
	}
	if len(artists) == 0 {
		artists = []string{track.Artist}
	}
	p.Artists = artists
	played := time.UnixMilli(p.PlayedAt)
	switch {
	case p.ClientID == "" || tooLong(p.ClientID, musicMaxTrackIDLen):
		return p, errors.New("client_id is required")
	case len(artists) > musicMaxArtists || slices.ContainsFunc(artists, func(a string) bool { return tooLong(a, musicMaxFieldLen) }):
		return p, fmt.Errorf("play %s has too many or too long artists", p.ClientID)
	case played.Before(musicPlaysSince) || played.After(now.Add(time.Hour)):
		return p, fmt.Errorf("play %s has a played_at out of range", p.ClientID)
	case p.ListenedMs < 0 || p.ListenedMs > musicMaxPlayLength.Milliseconds():
		return p, fmt.Errorf("play %s has a listened_ms out of range", p.ClientID)
	case !slices.Contains(musicSourceKinds, p.SourceKind):
		return p, fmt.Errorf("play %s has an unknown source_kind", p.ClientID)
	case tooLong(p.SourceID, musicMaxURLLen) || tooLong(p.Device, musicMaxNameLen):
		return p, fmt.Errorf("play %s has a field that is too long", p.ClientID)
	}
	p.Counted = countsAsPlay(p)
	return p, nil
}

// RecordPlays godoc
// @Summary     Record songs played
// @Description Uploads plays from the app (any number it saved up, at most 500 at a time); one that does not check out is left out. Skips are stored too; a play counts by Last.fm's rule (half the song or four minutes). A play already uploaded (the same client_id) is ignored, so retrying is safe.
// @Tags        music
// @Accept      json
// @Param       body body models.MusicPlaysRequest true "Plays"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/plays [post]
func (h *MusicHandler) RecordPlays(w http.ResponseWriter, r *http.Request) {
	var req models.MusicPlaysRequest
	if !decodeMusicBody(w, r, &req) {
		return
	}
	if len(req.Plays) > musicMaxPlays {
		jsonError(w, fmt.Sprintf("at most %d plays per request", musicMaxPlays), http.StatusBadRequest)
		return
	}
	// A play that doesn't check out is left out, not the whole upload: the app drops what the
	// API turns down, and one bad song shouldn't cost the rest of its listening.
	now := time.Now()
	plays := make([]models.MusicPlay, 0, len(req.Plays))
	for _, p := range req.Plays {
		p, err := cleanMusicPlay(p, now)
		if err != nil {
			log.Printf("music: skipped a play: %v", err)
			continue
		}
		plays = append(plays, p)
	}
	if err := h.DB.AddMusicPlays(r.Context(), middleware.ClaimsFromCtx(r).UserID, plays); err != nil {
		musicDBError(w, err, "record plays")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// queryInt reads an optional integer query parameter.
func queryInt(r *http.Request, key string, fallback int64) (int64, error) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", key)
	}
	return n, nil
}

// History godoc
// @Summary     Listening history
// @Description Songs played (counted plays only), newest first. Page back with `before`, the last item's played_at.
// @Tags        music
// @Produce     json
// @Param       before query int false "Only plays started before this (ms since the epoch)"
// @Param       limit  query int false "At most this many (up to 200)" default(50)
// @Success     200 {object} models.MusicHistoryResponse
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/history [get]
func (h *MusicHandler) History(w http.ResponseWriter, r *http.Request) {
	before, err := queryInt(r, "before", time.Now().Add(time.Hour).UnixMilli())
	limit, err2 := queryInt(r, "limit", 50)
	if err = errors.Join(err, err2); err != nil || limit < 1 || limit > musicMaxHistory {
		jsonError(w, errText(err, "limit must be 1 to 200"), http.StatusBadRequest)
		return
	}
	items, err := h.DB.ListMusicHistory(r.Context(), middleware.ClaimsFromCtx(r).UserID, before, int(limit))
	if err != nil {
		musicDBError(w, err, "fetch history")
		return
	}
	jsonOK(w, models.MusicHistoryResponse{Items: items})
}

// errText is the error's message, or [fallback] when there's no error.
func errText(err error, fallback string) string {
	if err != nil {
		return err.Error()
	}
	return fallback
}

// Stats godoc
// @Summary     Listening stats
// @Description Minutes, plays, skips, top songs/artists/albums and when you listen, for a period: `year` (a calendar year in `tz`, for a Wrapped/Replay), else `from`–`to` (ms; the last 30 days by default). Hours and days are in `tz` (an IANA zone, UTC by default).
// @Tags        music
// @Produce     json
// @Param       year query int    false "A calendar year"
// @Param       from query int    false "Start (ms since the epoch)"
// @Param       to   query int    false "End, exclusive (ms since the epoch)"
// @Param       tz   query string false "IANA time zone" default(UTC)
// @Param       top  query int    false "Rows in each top list (up to 50)" default(10)
// @Success     200 {object} models.MusicStats
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/stats [get]
func (h *MusicHandler) Stats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tz, err := time.LoadLocation(q.Get("tz"))
	if err != nil {
		jsonError(w, "tz must be an IANA time zone", http.StatusBadRequest)
		return
	}
	now := time.Now()
	from, to := now.AddDate(0, 0, -30), now
	year, err := queryInt(r, "year", 0)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if year != 0 {
		if year < int64(musicPlaysSince.Year()) || year > int64(now.Year()) {
			jsonError(w, "year out of range", http.StatusBadRequest)
			return
		}
		from = time.Date(int(year), 1, 1, 0, 0, 0, 0, tz)
		to = from.AddDate(1, 0, 0)
	} else {
		f, err1 := queryInt(r, "from", from.UnixMilli())
		t, err2 := queryInt(r, "to", to.UnixMilli())
		if err := errors.Join(err1, err2); err != nil || f >= t {
			jsonError(w, errText(err, "from must be before to"), http.StatusBadRequest)
			return
		}
		from, to = time.UnixMilli(f), time.UnixMilli(t)
	}
	top, err := queryInt(r, "top", 10)
	if err != nil || top < 1 || top > musicMaxTop {
		jsonError(w, errText(err, "top must be 1 to 50"), http.StatusBadRequest)
		return
	}
	stats, err := h.DB.MusicStats(r.Context(), middleware.ClaimsFromCtx(r).UserID, from, to, tz, int(top))
	if err != nil {
		musicDBError(w, err, "compute stats")
		return
	}
	jsonOK(w, stats)
}
