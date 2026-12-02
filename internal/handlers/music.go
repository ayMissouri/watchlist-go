package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/ayMissouri/watchlist-go.git/internal/db"
	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

const (
	musicMaxBody       = 1 << 20
	musicMaxTracks     = 500 // per request
	musicMaxNameLen    = 100
	musicMaxDescLen    = 1000
	musicMaxFieldLen   = 500 // titles, artist names
	musicMaxURLLen     = 2048
	musicMaxTrackIDLen = 64
)

var musicLibraryKinds = []string{"album", "artist", "playlist"}

// MusicHandler serves the user's music library: their playlists, liked songs and saved
// Deezer albums, artists and playlists.
type MusicHandler struct {
	DB *db.DB
}

func decodeMusicBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, musicMaxBody)).Decode(v); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return false
	}
	return true
}

func musicPlaylistID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		jsonError(w, "invalid playlist id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

// musicDBError writes the response for a failed DB call.
func musicDBError(w http.ResponseWriter, err error, what string) {
	switch {
	case errors.Is(err, db.ErrMusicNotFound):
		jsonError(w, "playlist not found", http.StatusNotFound)
	case errors.Is(err, db.ErrMusicReorder):
		jsonError(w, err.Error(), http.StatusBadRequest)
	default:
		log.Printf("music: %s: %v", what, err)
		jsonError(w, "could not "+what, http.StatusInternalServerError)
	}
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// cleanMusicTrack trims the track and checks it has what the app needs to show it.
func cleanMusicTrack(t models.MusicTrack) (models.MusicTrack, error) {
	t.ID = strings.TrimSpace(t.ID)
	t.Title = strings.TrimSpace(t.Title)
	t.TitleShort = strings.TrimSpace(t.TitleShort)
	if t.TitleShort == "" {
		t.TitleShort = t.Title
	}
	t.Artist = strings.TrimSpace(t.Artist)
	t.Album = strings.TrimSpace(t.Album)
	switch {
	case t.ID == "" || tooLong(t.ID, musicMaxTrackIDLen):
		return t, errors.New("track id is required")
	case t.Title == "" || t.Artist == "":
		return t, fmt.Errorf("track %s needs a title and artist", t.ID)
	case tooLong(t.Title, musicMaxFieldLen) || tooLong(t.TitleShort, musicMaxFieldLen) || tooLong(t.Artist, musicMaxFieldLen) || tooLong(t.Album, musicMaxFieldLen):
		return t, fmt.Errorf("track %s has a field that is too long", t.ID)
	case tooLong(t.CoverURL, musicMaxURLLen) || (t.PreviewURL != nil && tooLong(*t.PreviewURL, musicMaxURLLen)):
		return t, fmt.Errorf("track %s has a URL that is too long", t.ID)
	case t.DurationSeconds < 0:
		return t, fmt.Errorf("track %s has a negative duration", t.ID)
	}
	if t.PreviewURL != nil && *t.PreviewURL == "" {
		t.PreviewURL = nil
	}
	return t, nil
}

// cleanMusicTracks cleans each track and drops repeats, keeping the first.
func cleanMusicTracks(tracks []models.MusicTrack) ([]models.MusicTrack, error) {
	if len(tracks) > musicMaxTracks {
		return nil, fmt.Errorf("at most %d tracks per request", musicMaxTracks)
	}
	seen := make(map[string]bool, len(tracks))
	out := make([]models.MusicTrack, 0, len(tracks))
	for _, t := range tracks {
		t, err := cleanMusicTrack(t)
		if err != nil {
			return nil, err
		}
		if !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, nil
}

func validPlaylistName(name string) bool {
	return name != "" && !tooLong(name, musicMaxNameLen)
}

// ListPlaylists godoc
// @Summary     List music playlists
// @Description The user's playlists, most recently changed first, without their tracks.
// @Tags        music
// @Produce     json
// @Success     200 {object} models.MusicPlaylistsResponse
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists [get]
func (h *MusicHandler) ListPlaylists(w http.ResponseWriter, r *http.Request) {
	items, err := h.DB.ListMusicPlaylists(r.Context(), middleware.ClaimsFromCtx(r).UserID)
	if err != nil {
		musicDBError(w, err, "fetch playlists")
		return
	}
	jsonOK(w, models.MusicPlaylistsResponse{Items: items})
}

// CreatePlaylist godoc
// @Summary     Create a music playlist
// @Description Creates a playlist, optionally with starting tracks. Send the full track objects. Returns the new playlist with its tracks.
// @Tags        music
// @Accept      json
// @Produce     json
// @Param       body body models.CreateMusicPlaylistRequest true "Playlist"
// @Success     201 {object} models.MusicPlaylist
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists [post]
func (h *MusicHandler) CreatePlaylist(w http.ResponseWriter, r *http.Request) {
	var req models.CreateMusicPlaylistRequest
	if !decodeMusicBody(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !validPlaylistName(req.Name) || tooLong(req.Description, musicMaxDescLen) {
		jsonError(w, fmt.Sprintf("name is required (at most %d characters), description at most %d", musicMaxNameLen, musicMaxDescLen), http.StatusBadRequest)
		return
	}
	tracks, err := cleanMusicTracks(req.Tracks)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID := middleware.ClaimsFromCtx(r).UserID
	id, err := h.DB.CreateMusicPlaylist(r.Context(), userID, req.Name, req.Description, tracks)
	if err != nil {
		musicDBError(w, err, "create playlist")
		return
	}
	p, err := h.DB.GetMusicPlaylist(r.Context(), userID, id)
	if err != nil {
		musicDBError(w, err, "fetch playlist")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(p)
}

// GetPlaylist godoc
// @Summary     Get a music playlist
// @Description The playlist with its tracks in order.
// @Tags        music
// @Produce     json
// @Param       id path int true "Playlist ID"
// @Success     200 {object} models.MusicPlaylist
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists/{id} [get]
func (h *MusicHandler) GetPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := musicPlaylistID(w, r)
	if !ok {
		return
	}
	p, err := h.DB.GetMusicPlaylist(r.Context(), middleware.ClaimsFromCtx(r).UserID, id)
	if err != nil {
		musicDBError(w, err, "fetch playlist")
		return
	}
	jsonOK(w, p)
}

// UpdatePlaylist godoc
// @Summary     Update a music playlist
// @Description Changes only the fields sent. An empty cover_url goes back to the first track's cover.
// @Tags        music
// @Accept      json
// @Param       id   path int                               true "Playlist ID"
// @Param       body body models.UpdateMusicPlaylistRequest true "Fields to change"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists/{id} [patch]
func (h *MusicHandler) UpdatePlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := musicPlaylistID(w, r)
	if !ok {
		return
	}
	var req models.UpdateMusicPlaylistRequest
	if !decodeMusicBody(w, r, &req) {
		return
	}
	if req.Name != nil {
		*req.Name = strings.TrimSpace(*req.Name)
		if !validPlaylistName(*req.Name) {
			jsonError(w, fmt.Sprintf("name must be 1 to %d characters", musicMaxNameLen), http.StatusBadRequest)
			return
		}
	}
	if (req.Description != nil && tooLong(*req.Description, musicMaxDescLen)) ||
		(req.CoverURL != nil && tooLong(*req.CoverURL, musicMaxURLLen)) {
		jsonError(w, "description or cover_url is too long", http.StatusBadRequest)
		return
	}
	if err := h.DB.UpdateMusicPlaylist(r.Context(), middleware.ClaimsFromCtx(r).UserID, id, req); err != nil {
		musicDBError(w, err, "update playlist")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeletePlaylist godoc
// @Summary     Delete a music playlist
// @Tags        music
// @Param       id path int true "Playlist ID"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists/{id} [delete]
func (h *MusicHandler) DeletePlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := musicPlaylistID(w, r)
	if !ok {
		return
	}
	if err := h.DB.DeleteMusicPlaylist(r.Context(), middleware.ClaimsFromCtx(r).UserID, id); err != nil {
		musicDBError(w, err, "delete playlist")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AddPlaylistTracks godoc
// @Summary     Add tracks to a music playlist
// @Description Appends the tracks in the order sent. Tracks already in the playlist keep their place. Send the full track objects.
// @Tags        music
// @Accept      json
// @Param       id   path int                       true "Playlist ID"
// @Param       body body models.MusicTracksRequest true "Tracks"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists/{id}/tracks [post]
func (h *MusicHandler) AddPlaylistTracks(w http.ResponseWriter, r *http.Request) {
	id, ok := musicPlaylistID(w, r)
	if !ok {
		return
	}
	var req models.MusicTracksRequest
	if !decodeMusicBody(w, r, &req) {
		return
	}
	tracks, err := cleanMusicTracks(req.Tracks)
	if err == nil && len(tracks) == 0 {
		err = errors.New("tracks is required")
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.DB.AddMusicPlaylistTracks(r.Context(), middleware.ClaimsFromCtx(r).UserID, id, tracks); err != nil {
		musicDBError(w, err, "add tracks")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemovePlaylistTrack godoc
// @Summary     Remove a track from a music playlist
// @Tags        music
// @Param       id      path int    true "Playlist ID"
// @Param       trackId path string true "Deezer track ID"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists/{id}/tracks/{trackId} [delete]
func (h *MusicHandler) RemovePlaylistTrack(w http.ResponseWriter, r *http.Request) {
	id, ok := musicPlaylistID(w, r)
	if !ok {
		return
	}
	err := h.DB.RemoveMusicPlaylistTrack(r.Context(), middleware.ClaimsFromCtx(r).UserID, id, chi.URLParam(r, "trackId"))
	if errors.Is(err, db.ErrMusicNotFound) {
		jsonError(w, "playlist or track not found", http.StatusNotFound)
		return
	}
	if err != nil {
		musicDBError(w, err, "remove track")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ReorderPlaylist godoc
// @Summary     Reorder a music playlist
// @Description Sets the order of the tracks. track_ids must list every track in the playlist exactly once.
// @Tags        music
// @Accept      json
// @Param       id   path int                                true "Playlist ID"
// @Param       body body models.ReorderMusicPlaylistRequest true "Track ids in their new order"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/playlists/{id}/order [put]
func (h *MusicHandler) ReorderPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := musicPlaylistID(w, r)
	if !ok {
		return
	}
	var req models.ReorderMusicPlaylistRequest
	if !decodeMusicBody(w, r, &req) {
		return
	}
	if err := h.DB.ReorderMusicPlaylist(r.Context(), middleware.ClaimsFromCtx(r).UserID, id, req.TrackIDs); err != nil {
		musicDBError(w, err, "reorder playlist")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListLikes godoc
// @Summary     List liked songs
// @Description The user's liked tracks, most recently liked first.
// @Tags        music
// @Produce     json
// @Success     200 {object} models.MusicLikesResponse
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/likes [get]
func (h *MusicHandler) ListLikes(w http.ResponseWriter, r *http.Request) {
	items, err := h.DB.ListMusicLikes(r.Context(), middleware.ClaimsFromCtx(r).UserID)
	if err != nil {
		musicDBError(w, err, "fetch liked songs")
		return
	}
	jsonOK(w, models.MusicLikesResponse{Items: items})
}

// Like godoc
// @Summary     Like a song
// @Description Likes the track; the body is the full track object and its id must match the path. Liking it again does nothing.
// @Tags        music
// @Accept      json
// @Param       trackId path string            true "Deezer track ID"
// @Param       body    body models.MusicTrack true "Track"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/likes/{trackId} [put]
func (h *MusicHandler) Like(w http.ResponseWriter, r *http.Request) {
	var t models.MusicTrack
	if !decodeMusicBody(w, r, &t) {
		return
	}
	t, err := cleanMusicTrack(t)
	if err == nil && t.ID != chi.URLParam(r, "trackId") {
		err = errors.New("track id in the body must match the path")
	}
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.DB.LikeMusicTrack(r.Context(), middleware.ClaimsFromCtx(r).UserID, t); err != nil {
		musicDBError(w, err, "like song")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Unlike godoc
// @Summary     Unlike a song
// @Tags        music
// @Param       trackId path string true "Deezer track ID"
// @Success     204
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/likes/{trackId} [delete]
func (h *MusicHandler) Unlike(w http.ResponseWriter, r *http.Request) {
	if err := h.DB.UnlikeMusicTrack(r.Context(), middleware.ClaimsFromCtx(r).UserID, chi.URLParam(r, "trackId")); err != nil {
		musicDBError(w, err, "unlike song")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListLibrary godoc
// @Summary     List the saved music library
// @Description Saved Deezer albums, artists and playlists, newest first.
// @Tags        music
// @Produce     json
// @Param       kind query string false "Only this kind" Enums(album, artist, playlist)
// @Success     200 {object} models.MusicLibraryResponse
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/library [get]
func (h *MusicHandler) ListLibrary(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && !validLibraryKind(kind) {
		jsonError(w, "kind must be album, artist or playlist", http.StatusBadRequest)
		return
	}
	items, err := h.DB.ListMusicLibrary(r.Context(), middleware.ClaimsFromCtx(r).UserID, kind)
	if err != nil {
		musicDBError(w, err, "fetch library")
		return
	}
	jsonOK(w, models.MusicLibraryResponse{Items: items})
}

func validLibraryKind(kind string) bool { return slices.Contains(musicLibraryKinds, kind) }

// SaveToLibrary godoc
// @Summary     Save to the music library
// @Description Saves a Deezer album, artist or playlist. Saving it again refreshes its title, subtitle and cover. kind and id come from the path.
// @Tags        music
// @Accept      json
// @Param       kind path string                  true "Kind" Enums(album, artist, playlist)
// @Param       id   path string                  true "Deezer ID"
// @Param       body body models.MusicLibraryItem true "title, subtitle, cover_url"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/library/{kind}/{id} [put]
func (h *MusicHandler) SaveToLibrary(w http.ResponseWriter, r *http.Request) {
	var it models.MusicLibraryItem
	if !decodeMusicBody(w, r, &it) {
		return
	}
	it.Kind, it.ID = chi.URLParam(r, "kind"), chi.URLParam(r, "id")
	it.Title = strings.TrimSpace(it.Title)
	switch {
	case !validLibraryKind(it.Kind):
		jsonError(w, "kind must be album, artist or playlist", http.StatusBadRequest)
		return
	case it.ID == "" || tooLong(it.ID, musicMaxTrackIDLen):
		jsonError(w, "invalid id", http.StatusBadRequest)
		return
	case it.Title == "" || tooLong(it.Title, musicMaxFieldLen) || tooLong(it.Subtitle, musicMaxFieldLen) || tooLong(it.CoverURL, musicMaxURLLen):
		jsonError(w, "title is required; title, subtitle or cover_url is too long", http.StatusBadRequest)
		return
	}
	if err := h.DB.SaveMusicLibraryItem(r.Context(), middleware.ClaimsFromCtx(r).UserID, it); err != nil {
		musicDBError(w, err, "save to library")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveFromLibrary godoc
// @Summary     Remove from the music library
// @Tags        music
// @Param       kind path string true "Kind" Enums(album, artist, playlist)
// @Param       id   path string true "Deezer ID"
// @Success     204
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/library/{kind}/{id} [delete]
func (h *MusicHandler) RemoveFromLibrary(w http.ResponseWriter, r *http.Request) {
	err := h.DB.DeleteMusicLibraryItem(r.Context(), middleware.ClaimsFromCtx(r).UserID, chi.URLParam(r, "kind"), chi.URLParam(r, "id"))
	if err != nil {
		musicDBError(w, err, "remove from library")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
