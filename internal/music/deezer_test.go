package music

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func testService(deezerURL, lyricsURL string) *Service {
	deezer := newDeezerClient()
	deezer.baseURL = deezerURL
	lyrics := newLyricsClient()
	lyrics.baseURL = lyricsURL
	return &Service{deezer: deezer, lyrics: lyrics}
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}

func TestSearchFansOutAndParsesModels(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path] = r.URL.RawQuery
		mu.Unlock()
		if r.Header.Get("Accept") != "application/json" || r.Header.Get("User-Agent") != browserUA {
			t.Errorf("missing Deezer headers: %v", r.Header)
		}
		var data any
		switch r.URL.Path {
		case "/search":
			data = []any{map[string]any{
				"id": 42, "title_short": "Song", "artist": map[string]any{"name": "Artist"},
				"album":    map[string]any{"title": "Album", "cover_big": "cover"},
				"duration": 201, "explicit_lyrics": 1, "preview": "preview", "track_position": 2,
			}}
		case "/search/artist":
			data = []any{map[string]any{"id": 7, "name": "Artist", "nb_fan": 100, "nb_album": 3, "picture_xl": "picture"}}
		case "/search/album":
			data = []any{map[string]any{"id": 8, "title": "Album", "artist": map[string]any{"id": 7, "name": "Artist"}, "nb_tracks": 9, "cover_medium": "cover"}}
		case "/search/playlist":
			data = []any{map[string]any{"id": 9, "title": "Playlist", "creator": map[string]any{"name": "Curator"}, "nb_tracks": 4}}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(t, w, map[string]any{"data": data})
	}))
	defer server.Close()

	got := testService(server.URL, "").Search(t.Context(), " query ")
	if len(got.Tracks) != 1 || len(got.Artists) != 1 || len(got.Albums) != 1 || len(got.Playlists) != 1 {
		t.Fatalf("missing search section: %+v", got)
	}
	track := got.Tracks[0]
	if track.ID != "42" || track.Title != "Song" || track.TitleShort != "Song" || track.Artist != "Artist" ||
		track.Album != "Album" || track.CoverURL != "cover" || track.DurationSeconds != 201 || !track.Explicit ||
		track.PreviewURL == nil || *track.PreviewURL != "preview" || track.TrackPosition != 2 {
		t.Errorf("bad track parse: %+v", track)
	}
	if got.Artists[0].FanCount != 100 || got.Artists[0].AlbumCount != 3 || got.Artists[0].PictureURL != "picture" {
		t.Errorf("bad artist parse: %+v", got.Artists[0])
	}
	if got.Albums[0].ArtistID != "7" || got.Albums[0].ArtistName != "Artist" || got.Playlists[0].Creator != "Curator" {
		t.Errorf("bad album/playlist parse: %+v %+v", got.Albums[0], got.Playlists[0])
	}
	for path, limit := range map[string]string{"/search": "30", "/search/artist": "15", "/search/album": "15", "/search/playlist": "15"} {
		if calls[path] == "" || !strings.Contains(calls[path], "q=query") || !strings.Contains(calls[path], "limit="+limit) {
			t.Errorf("%s: unexpected query %q", path, calls[path])
		}
	}
}

func TestSearchFailuresBecomeEmptySections(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	got := testService(server.URL, "").Search(t.Context(), "anything")
	if got.Tracks == nil || got.Artists == nil || got.Albums == nil || got.Playlists == nil {
		t.Fatalf("sections must be empty arrays: %+v", got)
	}
}

func TestFeaturedLabelsQueriesAndEmptySections(t *testing.T) {
	queries := map[string]bool{}
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/chart/0/tracks" {
			writeJSON(t, w, map[string]any{"data": []any{map[string]any{"id": 1, "title": "Global"}}})
			return
		}
		query := r.URL.Query().Get("q")
		mu.Lock()
		queries[query] = true
		mu.Unlock()
		data := []any{}
		if query == "Top Pop Hits" {
			data = []any{map[string]any{"id": 2, "title": "Pop"}}
		}
		writeJSON(t, w, map[string]any{"data": data})
	}))
	defer server.Close()

	got := testService(server.URL, "").Featured(t.Context())
	if len(got) != 2 || len(got["Top Global & Trending Hits"]) != 1 || len(got["Pop Essentials"]) != 1 {
		t.Fatalf("unexpected featured map: %+v", got)
	}
	for _, section := range featuredSections[1:] {
		if !queries[section.query] {
			t.Errorf("missing exact query %q", section.query)
		}
	}
}

func TestReleaseAndPlaylistFallbacks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/editorial/0/releases":
			writeJSON(t, w, map[string]any{"data": []any{}})
		case "/chart/0/albums":
			writeJSON(t, w, map[string]any{"data": []any{map[string]any{"id": 1, "title": "Chart album"}}})
		case "/chart/0/playlists":
			w.WriteHeader(http.StatusBadGateway)
		case "/editorial/0/selection":
			writeJSON(t, w, map[string]any{"data": []any{map[string]any{"id": 2, "title": "Editorial playlist"}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	service := testService(server.URL, "")
	if got := service.NewReleases(t.Context()); len(got) != 1 || got[0].Title != "Chart album" {
		t.Errorf("release fallback: %+v", got)
	}
	if got := service.CuratedPlaylists(t.Context()); len(got) != 1 || got[0].Title != "Editorial playlist" {
		t.Errorf("playlist fallback: %+v", got)
	}
}

func TestArtistAlbumPlaylistAndGenres(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/artist/7":
			writeJSON(t, w, map[string]any{"id": 7, "name": "Artist"})
		case "/artist/7/top":
			writeJSON(t, w, map[string]any{"data": []any{map[string]any{"id": 1, "title": "Top"}}})
		case "/artist/7/albums", "/artist/7/related":
			writeJSON(t, w, map[string]any{"data": []any{}})
		case "/album/8":
			writeJSON(t, w, map[string]any{"id": 8, "title": "Album", "tracks": map[string]any{"data": []any{map[string]any{"id": 2, "title": "Inline"}}}})
		case "/playlist/9":
			writeJSON(t, w, map[string]any{"id": 9, "title": "Playlist"})
		case "/playlist/9/tracks":
			writeJSON(t, w, map[string]any{"data": []any{map[string]any{"id": 3, "title": "Fetched"}}})
		case "/genre":
			writeJSON(t, w, map[string]any{"data": []any{map[string]any{"id": 0, "name": "All"}, map[string]any{"id": 10, "name": "Jazz"}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	service := testService(server.URL, "")
	if artist := service.Artist(t.Context(), "7"); artist == nil || artist.Artist.Name != "Artist" || len(artist.TopTracks) != 1 || artist.TopTracks[0].Title != "Top" {
		t.Errorf("artist details: %+v", artist)
	}
	if album := service.Album(t.Context(), "8"); album == nil || len(album.Tracks) != 1 || album.Tracks[0].Title != "Inline" {
		t.Errorf("inline album tracks: %+v", album)
	}
	if playlist := service.Playlist(t.Context(), "9"); playlist == nil || len(playlist.Tracks) != 1 || playlist.Tracks[0].Title != "Fetched" {
		t.Errorf("fetched playlist tracks: %+v", playlist)
	}
	if genres := service.Genres(t.Context()); len(genres) != 1 || genres[0].ID != "10" {
		t.Errorf("genre filtering: %+v", genres)
	}
}
