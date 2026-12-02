package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ayMissouri/watchlist-go.git/internal/music"
)

type MusicBrowseHandler struct {
	Service *music.Service
}

// SearchMusic godoc
// @Summary  Search music
// @Tags     music
// @Produce  json
// @Param    q query string true "Search query"
// @Success  200 {object} models.MusicSearchResponse
// @Router   /music/search [get]
func (h *MusicBrowseHandler) Search(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Search(r.Context(), r.URL.Query().Get("q")))
}

// FeaturedMusic godoc
// @Summary  Featured music sections
// @Tags     music
// @Produce  json
// @Success  200 {object} map[string][]models.MusicTrack
// @Router   /music/featured [get]
func (h *MusicBrowseHandler) Featured(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Featured(r.Context()))
}

// TrendingArtists godoc
// @Summary  Trending music artists
// @Tags     music
// @Produce  json
// @Success  200 {array} models.MusicArtist
// @Router   /music/trending-artists [get]
func (h *MusicBrowseHandler) TrendingArtists(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.TrendingArtists(r.Context()))
}

// NewMusicReleases godoc
// @Summary  New music releases
// @Tags     music
// @Produce  json
// @Success  200 {array} models.MusicAlbum
// @Router   /music/new-releases [get]
func (h *MusicBrowseHandler) NewReleases(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.NewReleases(r.Context()))
}

// CuratedMusicPlaylists godoc
// @Summary  Curated music playlists
// @Tags     music
// @Produce  json
// @Success  200 {array} models.MusicPlaylistDetail
// @Router   /music/curated-playlists [get]
func (h *MusicBrowseHandler) CuratedPlaylists(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.CuratedPlaylists(r.Context()))
}

// MusicGenres godoc
// @Summary  Music genres
// @Tags     music
// @Produce  json
// @Success  200 {array} models.MusicGenre
// @Router   /music/genres [get]
func (h *MusicBrowseHandler) Genres(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Genres(r.Context()))
}

// MusicGenreTracks godoc
// @Summary  Tracks for a music genre
// @Tags     music
// @Produce  json
// @Param    name query string true "Genre name"
// @Success  200 {array} models.MusicTrack
// @Router   /music/genre-tracks [get]
func (h *MusicBrowseHandler) GenreTracks(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.GenreTracks(r.Context(), r.URL.Query().Get("name")))
}

// MusicArtistDetails godoc
// @Summary  Music artist details
// @Tags     music
// @Produce  json
// @Param    id path string true "Deezer artist ID"
// @Success  200 {object} models.MusicArtistDetails
// @Router   /music/artist/{id} [get]
func (h *MusicBrowseHandler) Artist(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Artist(r.Context(), chi.URLParam(r, "id")))
}

// MusicAlbumDetails godoc
// @Summary  Music album details
// @Tags     music
// @Produce  json
// @Param    id path string true "Deezer album ID"
// @Success  200 {object} models.MusicAlbum
// @Router   /music/album/{id} [get]
func (h *MusicBrowseHandler) Album(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Album(r.Context(), chi.URLParam(r, "id")))
}

// MusicPlaylistDetails godoc
// @Summary  Deezer playlist details
// @Tags     music
// @Produce  json
// @Param    id path string true "Deezer playlist ID"
// @Success  200 {object} models.MusicPlaylistDetail
// @Router   /music/playlist/{id} [get]
func (h *MusicBrowseHandler) Playlist(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Playlist(r.Context(), chi.URLParam(r, "id")))
}

// MusicTrackLyrics godoc
// @Summary  Lyrics for a music track
// @Tags     music
// @Produce  json
// @Param    id path string true "Deezer track ID"
// @Success  200 {object} models.LyricsData
// @Router   /music/track/{id}/lyrics [get]
func (h *MusicBrowseHandler) Lyrics(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, h.Service.Lyrics(r.Context(), chi.URLParam(r, "id")))
}
