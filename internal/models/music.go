package models

// MusicTrack is a Deezer track as the app shows it. Clients send the whole object when
// saving a track, so playlists and likes render without calling Deezer again.
type MusicTrack struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	TitleShort      string  `json:"title_short"`
	Artist          string  `json:"artist"`
	Album           string  `json:"album"`
	CoverURL        string  `json:"cover_url"`
	DurationSeconds int     `json:"duration_seconds"`
	Explicit        bool    `json:"explicit"`
	PreviewURL      *string `json:"preview_url,omitempty"`
	TrackPosition   int     `json:"track_position"`
}

type MusicArtist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	FanCount   int    `json:"fan_count"`
	AlbumCount int    `json:"album_count"`
	PictureURL string `json:"picture_url"`
}

type MusicAlbum struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	ArtistName  string       `json:"artist_name"`
	ArtistID    string       `json:"artist_id"`
	ReleaseDate string       `json:"release_date"`
	TrackCount  int          `json:"track_count"`
	CoverURL    string       `json:"cover_url"`
	Tracks      []MusicTrack `json:"tracks,omitempty"`
}

type MusicPlaylistDetail struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Creator     string       `json:"creator"`
	ReleaseDate string       `json:"release_date"`
	TrackCount  int          `json:"track_count"`
	CoverURL    string       `json:"cover_url"`
	Tracks      []MusicTrack `json:"tracks,omitempty"`
}

type MusicGenre struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type MusicSearchResponse struct {
	Tracks    []MusicTrack          `json:"tracks"`
	Artists   []MusicArtist         `json:"artists"`
	Albums    []MusicAlbum          `json:"albums"`
	Playlists []MusicPlaylistDetail `json:"playlists"`
}

type MusicArtistDetails struct {
	Artist         MusicArtist   `json:"artist"`
	TopTracks      []MusicTrack  `json:"top_tracks"`
	Albums         []MusicAlbum  `json:"albums"`
	RelatedArtists []MusicArtist `json:"related_artists"`
}

type LyricsLine struct {
	TimestampMs int    `json:"timestamp_ms"`
	Text        string `json:"text"`
}

type LyricsData struct {
	TrackID     string       `json:"track_id"`
	IsSynced    bool         `json:"is_synced"`
	PlainLyrics string       `json:"plain_lyrics"`
	SyncedLines []LyricsLine `json:"synced_lines"`
}

func EmptyLyrics(trackID string) LyricsData {
	return LyricsData{TrackID: trackID, SyncedLines: []LyricsLine{}}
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
