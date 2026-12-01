package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/ayMissouri/watchlist-go.git/internal/auth"
	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
)

const maxYoutubeTokenBytes = 4 << 10

// YoutubeToken godoc
// @Summary     Get the YouTube sign-in
// @Description The YouTube sign-in the apps saved (an object they define: refresh token and OAuth client), so one sign-in covers every device. Stored encrypted (AES-256-GCM, YOUTUBE_TOKEN_KEY) and never part of /auth/me. 200 with `token` null means the user signed out of YouTube; 204 means none was ever saved. 503 `unavailable` when the server has no key.
// @Tags        auth
// @Produce     json
// @Success     200 {object} map[string]any
// @Success     204
// @Failure     401 {object} map[string]string
// @Failure     503 {object} map[string]string
// @Security    BearerAuth
// @Router      /auth/youtube [get]
func (h *AuthHandler) YoutubeToken(w http.ResponseWriter, r *http.Request) {
	userID := middleware.ClaimsFromCtx(r).UserID
	sealed, err := h.DB.GetYoutubeToken(r.Context(), userID)
	if err != nil {
		jsonError(w, "user not found", http.StatusNotFound)
		return
	}
	switch {
	case sealed == nil:
		w.WriteHeader(http.StatusNoContent)
	case len(sealed) == 0:
		jsonOK(w, map[string]any{"token": nil})
	default:
		plain, err := auth.Open(userID, sealed)
		if errors.Is(err, auth.ErrNoSealKey) {
			jsonError(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if err != nil {
			// A rotated key: as good as never saved, the next sign-in replaces it.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		jsonOK(w, map[string]json.RawMessage{"token": plain})
	}
}

// SetYoutubeToken godoc
// @Summary     Save the YouTube sign-in
// @Description Saves the body (a JSON object of at most 4 KB) as the user's YouTube sign-in, encrypted. 503 `unavailable` when the server has no key.
// @Tags        auth
// @Accept      json
// @Param       body body map[string]any true "The sign-in"
// @Success     204
// @Failure     400 {object} map[string]string
// @Failure     401 {object} map[string]string
// @Failure     503 {object} map[string]string
// @Security    BearerAuth
// @Router      /auth/youtube [put]
func (h *AuthHandler) SetYoutubeToken(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxYoutubeTokenBytes+1))
	var obj map[string]json.RawMessage
	if err != nil || len(body) > maxYoutubeTokenBytes || json.Unmarshal(body, &obj) != nil || obj == nil {
		jsonError(w, "body must be a JSON object of at most 4 KB", http.StatusBadRequest)
		return
	}
	userID := middleware.ClaimsFromCtx(r).UserID
	sealed, err := auth.Seal(userID, body)
	if err != nil {
		jsonError(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := h.DB.SetYoutubeToken(r.Context(), userID, sealed); err != nil {
		jsonError(w, "could not save", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteYoutubeToken godoc
// @Summary     Sign out of YouTube everywhere
// @Description Drops the saved YouTube sign-in and records the sign-out, so the other devices sign out too.
// @Tags        auth
// @Success     204
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /auth/youtube [delete]
func (h *AuthHandler) DeleteYoutubeToken(w http.ResponseWriter, r *http.Request) {
	if err := h.DB.SetYoutubeToken(r.Context(), middleware.ClaimsFromCtx(r).UserID, []byte{}); err != nil {
		jsonError(w, "could not save", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
