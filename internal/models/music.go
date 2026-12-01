package models

// MusicTrack is a Deezer track as the app shows it. Clients send the whole object when
// saving a track, so playlists and likes render without calling Deezer again.
type MusicTrack struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Artist          string  `json:"artist"`
	Album           string  `json:"album"`
	CoverURL        string  `json:"cover_url"`
	DurationSeconds int     `json:"duration_seconds"`
	Explicit        bool    `json:"explicit"`
	PreviewURL      *string `json:"preview_url,omitempty"`
}

type MusicPlaylist struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// CoverURL is the custom cover, else the first track's cover, else empty.
	CoverURL   string       `json:"cover_url"`
	TrackCount int          `json:"track_count"`
	CreatedAt  int64        `json:"created_at"`
	UpdatedAt  int64        `json:"updated_at"`
	Tracks     []MusicTrack `json:"tracks,omitempty"`
}

type MusicPlaylistsResponse struct {
	Items []MusicPlaylist `json:"items"`
}

type CreateMusicPlaylistRequest struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Tracks      []MusicTrack `json:"tracks"`
}

// UpdateMusicPlaylistRequest changes only the fields sent. An empty cover_url goes back
// to the first track's cover.
type UpdateMusicPlaylistRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	CoverURL    *string `json:"cover_url"`
}

type MusicTracksRequest struct {
	Tracks []MusicTrack `json:"tracks"`
}

type ReorderMusicPlaylistRequest struct {
	TrackIDs []string `json:"track_ids"`
}

type LikedMusicTrack struct {
	MusicTrack
	LikedAt int64 `json:"liked_at"`
}

type MusicLikesResponse struct {
	Items []LikedMusicTrack `json:"items"`
}

// MusicLibraryItem is a Deezer album, artist or playlist the user saved.
type MusicLibraryItem struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	CoverURL string `json:"cover_url"`
	SavedAt  int64  `json:"saved_at"`
}

type MusicLibraryResponse struct {
	Items []MusicLibraryItem `json:"items"`
}
