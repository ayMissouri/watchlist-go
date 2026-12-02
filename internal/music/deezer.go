package music

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

const (
	deezerBaseURL = "https://api.deezer.com"
	browserUA     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"
	metadataTTL   = 4 * time.Hour
	searchTTL     = 12 * time.Hour
)

type deezerClient struct {
	httpClient *http.Client
	baseURL    string
	cache      *ttlCache
}

func newDeezerClient() *deezerClient {
	return &deezerClient{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		baseURL:    deezerBaseURL,
		cache:      newTTLCache(),
	}
}

func (c *deezerClient) get(ctx context.Context, path string, query url.Values, out any) error {
	u := c.baseURL + path
	if encoded := query.Encode(); encoded != "" {
		separator := "?"
		if strings.Contains(u, "?") {
			separator = "&"
		}
		u += separator + encoded
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", browserUA)
	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("deezer returned %d", res.StatusCode)
	}
	decoder := json.NewDecoder(res.Body)
	decoder.UseNumber()
	return decoder.Decode(out)
}

func (c *deezerClient) object(ctx context.Context, path string) (map[string]any, error) {
	var object map[string]any
	err := c.get(ctx, path, nil, &object)
	return object, err
}

func (c *deezerClient) list(ctx context.Context, path string, limit int) ([]map[string]any, error) {
	query := url.Values{}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	var envelope struct {
		Data []map[string]any `json:"data"`
	}
	if err := c.get(ctx, path, query, &envelope); err != nil {
		return nil, err
	}
	if envelope.Data == nil {
		envelope.Data = []map[string]any{}
	}
	return envelope.Data, nil
}

func valueString(value any) (string, bool) {
	switch value := value.(type) {
	case nil:
		return "", false
	case string:
		return value, true
	case json.Number:
		return value.String(), true
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(value), true
	default:
		return fmt.Sprint(value), true
	}
}

func firstString(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := object[key]; ok {
			if text, ok := valueString(value); ok {
				return text
			}
		}
	}
	return ""
}

func fallbackString(object map[string]any, fallback string, keys ...string) string {
	for _, key := range keys {
		if value, exists := object[key]; exists && value != nil {
			return firstString(object, key)
		}
	}
	return fallback
}

func firstInt(object map[string]any, keys ...string) int {
	for _, key := range keys {
		value, exists := object[key]
		if !exists || value == nil {
			continue
		}
		switch value := value.(type) {
		case json.Number:
			n, _ := value.Int64()
			return int(n)
		case float64:
			return int(value)
		case string:
			n, _ := strconv.Atoi(value)
			return n
		case int:
			return value
		}
	}
	return 0
}

func objectValue(object map[string]any, key string) map[string]any {
	value, _ := object[key].(map[string]any)
	return value
}

func coverURL(object map[string]any) string {
	if album := objectValue(object, "album"); album != nil {
		for _, key := range []string{"cover_xl", "cover_big", "cover_medium", "cover_small"} {
			if value, exists := album[key]; exists && value != nil {
				return firstString(album, key)
			}
		}
	}
	return firstString(object, "cover_xl", "cover_big", "cover_medium", "cover_small", "cover", "coverUrl", "cover_url")
}

func parseTrack(object map[string]any) models.MusicTrack {
	artist := "Unknown Artist"
	if value, exists := object["artist"]; exists {
		switch value := value.(type) {
		case map[string]any:
			artist = fallbackString(value, "Unknown Artist", "name")
		case string:
			artist = value
		}
	}
	album := "Unknown Album"
	if value, exists := object["album"]; exists {
		switch value := value.(type) {
		case map[string]any:
			album = fallbackString(value, "Unknown Album", "title")
		case string:
			album = value
		}
	}
	explicit := object["explicit_lyrics"]
	if explicit == nil {
		explicit = object["explicit"]
	}
	isExplicit := explicit == true || explicit == json.Number("1") || explicit == float64(1) || explicit == "1"
	var preview *string
	if value := firstString(object, "preview", "previewUrl", "preview_url"); value != "" {
		preview = &value
	}
	return models.MusicTrack{
		ID:              firstString(object, "id"),
		Title:           fallbackString(object, "Unknown Track", "title", "title_short"),
		TitleShort:      fallbackString(object, fallbackString(object, "Unknown Track", "title"), "title_short", "title"),
		Artist:          artist,
		Album:           album,
		CoverURL:        coverURL(object),
		DurationSeconds: firstInt(object, "duration", "durationSeconds", "duration_seconds"),
		Explicit:        isExplicit,
		PreviewURL:      preview,
		TrackPosition:   firstInt(object, "track_position", "trackNumber", "track_number"),
	}
}

func parseArtist(object map[string]any) models.MusicArtist {
	return models.MusicArtist{
		ID:         firstString(object, "id"),
		Name:       fallbackString(object, "Artist", "name"),
		FanCount:   firstInt(object, "nb_fan", "nbFan", "fanCount", "fan_count"),
		AlbumCount: firstInt(object, "nb_album", "nbAlbum", "albumCount", "album_count"),
		PictureURL: firstString(object, "picture_xl", "picture_big", "picture_medium", "picture_small", "picture", "pictureUrl", "picture_url"),
	}
}

func parseAlbum(object map[string]any) models.MusicAlbum {
	artist := objectValue(object, "artist")
	album := models.MusicAlbum{
		ID:          firstString(object, "id"),
		Title:       fallbackString(object, "Album", "title"),
		ArtistName:  fallbackString(object, "Unknown Artist", "artistName", "artist_name"),
		ArtistID:    firstString(object, "artistId", "artist_id"),
		ReleaseDate: firstString(object, "release_date", "releaseDate"),
		TrackCount:  firstInt(object, "nb_tracks", "nbTracks", "trackCount", "track_count"),
		CoverURL:    coverURL(object),
	}
	if artist != nil {
		album.ArtistName = fallbackString(artist, "Unknown Artist", "name")
		album.ArtistID = firstString(artist, "id")
	}
	if tracks := objectValue(object, "tracks"); tracks != nil {
		if data, ok := tracks["data"].([]any); ok {
			album.Tracks = make([]models.MusicTrack, 0, len(data))
			for _, item := range data {
				if track, ok := item.(map[string]any); ok {
					album.Tracks = append(album.Tracks, parseTrack(track))
				}
			}
		}
	}
	return album
}

func parsePlaylist(object map[string]any) models.MusicPlaylistDetail {
	creator := objectValue(object, "creator")
	playlist := models.MusicPlaylistDetail{
		ID:          firstString(object, "id"),
		Title:       fallbackString(object, "Album", "title"),
		Creator:     fallbackString(object, "Unknown Creator", "creatorName", "creator_name"),
		ReleaseDate: firstString(object, "release_date", "releaseDate"),
		TrackCount:  firstInt(object, "nb_tracks", "nbTracks", "trackCount", "track_count"),
		CoverURL:    coverURL(object),
	}
	if creator != nil {
		playlist.Creator = fallbackString(creator, "Unknown Creator", "name")
	}
	if tracks := objectValue(object, "tracks"); tracks != nil {
		if data, ok := tracks["data"].([]any); ok {
			playlist.Tracks = make([]models.MusicTrack, 0, len(data))
			for _, item := range data {
				if track, ok := item.(map[string]any); ok {
					playlist.Tracks = append(playlist.Tracks, parseTrack(track))
				}
			}
		}
	}
	return playlist
}

func tracks(objects []map[string]any) []models.MusicTrack {
	out := make([]models.MusicTrack, 0, len(objects))
	for _, object := range objects {
		out = append(out, parseTrack(object))
	}
	return out
}

func artists(objects []map[string]any) []models.MusicArtist {
	out := make([]models.MusicArtist, 0, len(objects))
	for _, object := range objects {
		out = append(out, parseArtist(object))
	}
	return out
}

func albums(objects []map[string]any) []models.MusicAlbum {
	out := make([]models.MusicAlbum, 0, len(objects))
	for _, object := range objects {
		out = append(out, parseAlbum(object))
	}
	return out
}

func playlists(objects []map[string]any) []models.MusicPlaylistDetail {
	out := make([]models.MusicPlaylistDetail, 0, len(objects))
	for _, object := range objects {
		out = append(out, parsePlaylist(object))
	}
	return out
}

func (c *deezerClient) trackList(ctx context.Context, path string, limit int) ([]models.MusicTrack, error) {
	key := fmt.Sprintf("tracks:%s:%d", path, limit)
	return cached(c.cache, key, searchTTL, func() ([]models.MusicTrack, error) {
		objects, err := c.list(ctx, path, limit)
		return tracks(objects), err
	})
}

func (c *deezerClient) artistList(ctx context.Context, path string, limit int) ([]models.MusicArtist, error) {
	key := fmt.Sprintf("artists:%s:%d", path, limit)
	return cached(c.cache, key, metadataTTL, func() ([]models.MusicArtist, error) {
		objects, err := c.list(ctx, path, limit)
		return artists(objects), err
	})
}

func (c *deezerClient) albumList(ctx context.Context, path string, limit int) ([]models.MusicAlbum, error) {
	key := fmt.Sprintf("albums:%s:%d", path, limit)
	return cached(c.cache, key, metadataTTL, func() ([]models.MusicAlbum, error) {
		objects, err := c.list(ctx, path, limit)
		return albums(objects), err
	})
}

func (c *deezerClient) playlistList(ctx context.Context, path string, limit int) ([]models.MusicPlaylistDetail, error) {
	key := fmt.Sprintf("playlists:%s:%d", path, limit)
	return cached(c.cache, key, metadataTTL, func() ([]models.MusicPlaylistDetail, error) {
		objects, err := c.list(ctx, path, limit)
		return playlists(objects), err
	})
}

func (c *deezerClient) searchTracks(ctx context.Context, query string, limit int) ([]models.MusicTrack, error) {
	return c.trackList(ctx, "/search?"+url.Values{"q": {query}}.Encode(), limit)
}

func (c *deezerClient) track(ctx context.Context, id string) (models.MusicTrack, error) {
	return cached(c.cache, "track:"+id, metadataTTL, func() (models.MusicTrack, error) {
		object, err := c.object(ctx, "/track/"+url.PathEscape(id))
		return parseTrack(object), err
	})
}

func (c *deezerClient) artist(ctx context.Context, id string) (*models.MusicArtistDetails, error) {
	type result struct {
		detail  *models.MusicArtistDetails
		artist  models.MusicArtist
		top     []models.MusicTrack
		albums  []models.MusicAlbum
		related []models.MusicArtist
		err     error
	}
	key := "artist:" + id
	if value, ok := c.cache.get(key); ok {
		if detail, ok := value.(*models.MusicArtistDetails); ok {
			return detail, nil
		}
	}
	var res result
	res.top, res.albums, res.related = []models.MusicTrack{}, []models.MusicAlbum{}, []models.MusicArtist{}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		object, err := c.object(ctx, "/artist/"+url.PathEscape(id))
		if err != nil {
			res.err = err
			return
		}
		res.artist = parseArtist(object)
	}()
	go func() {
		defer wg.Done()
		res.top, _ = c.trackList(ctx, "/artist/"+url.PathEscape(id)+"/top", 50)
		if res.top == nil {
			res.top = []models.MusicTrack{}
		}
	}()
	go func() {
		defer wg.Done()
		res.albums, _ = c.albumList(ctx, "/artist/"+url.PathEscape(id)+"/albums", 50)
		if res.albums == nil {
			res.albums = []models.MusicAlbum{}
		}
	}()
	go func() {
		defer wg.Done()
		res.related, _ = c.artistList(ctx, "/artist/"+url.PathEscape(id)+"/related", 20)
		if res.related == nil {
			res.related = []models.MusicArtist{}
		}
	}()
	wg.Wait()
	if res.err != nil {
		return nil, res.err
	}
	res.detail = &models.MusicArtistDetails{Artist: res.artist, TopTracks: res.top, Albums: res.albums, RelatedArtists: res.related}
	c.cache.set(key, res.detail, metadataTTL)
	return res.detail, nil
}

func (c *deezerClient) album(ctx context.Context, id string) (*models.MusicAlbum, error) {
	return cached(c.cache, "album:"+id, metadataTTL, func() (*models.MusicAlbum, error) {
		object, err := c.object(ctx, "/album/"+url.PathEscape(id))
		if err != nil {
			return nil, err
		}
		album := parseAlbum(object)
		if album.Tracks == nil {
			album.Tracks, err = c.trackList(ctx, "/album/"+url.PathEscape(id)+"/tracks", 100)
			if err != nil {
				return nil, err
			}
		}
		return &album, nil
	})
}

func (c *deezerClient) playlist(ctx context.Context, id string) (*models.MusicPlaylistDetail, error) {
	return cached(c.cache, "playlist:"+id, metadataTTL, func() (*models.MusicPlaylistDetail, error) {
		object, err := c.object(ctx, "/playlist/"+url.PathEscape(id))
		if err != nil {
			return nil, err
		}
		playlist := parsePlaylist(object)
		if playlist.Tracks == nil {
			playlist.Tracks, err = c.trackList(ctx, "/playlist/"+url.PathEscape(id)+"/tracks", 100)
			if err != nil {
				return nil, err
			}
		}
		return &playlist, nil
	})
}

func normalizeEmptyTracks(items []models.MusicTrack) []models.MusicTrack {
	if items == nil {
		return []models.MusicTrack{}
	}
	return items
}

func cleanQuery(value string) string {
	return strings.TrimSpace(value)
}
