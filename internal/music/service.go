package music

import (
	"context"
	"net/url"
	"sync"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

type Service struct {
	deezer *deezerClient
	lyrics *lyricsClient
}

func NewService() *Service {
	return &Service{deezer: newDeezerClient(), lyrics: newLyricsClient()}
}

func queryValues(query string) string {
	return url.Values{"q": {query}}.Encode()
}

func emptySearch() models.MusicSearchResponse {
	return models.MusicSearchResponse{
		Tracks:    []models.MusicTrack{},
		Artists:   []models.MusicArtist{},
		Albums:    []models.MusicAlbum{},
		Playlists: []models.MusicPlaylistDetail{},
	}
}

func (s *Service) Search(ctx context.Context, query string) models.MusicSearchResponse {
	result := emptySearch()
	query = cleanQuery(query)
	if query == "" {
		return result
	}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		result.Tracks, _ = s.deezer.searchTracks(ctx, query, 30)
		result.Tracks = normalizeEmptyTracks(result.Tracks)
	}()
	go func() {
		defer wg.Done()
		result.Artists, _ = s.deezer.artistList(ctx, "/search/artist?"+queryValues(query), 15)
		if result.Artists == nil {
			result.Artists = []models.MusicArtist{}
		}
	}()
	go func() {
		defer wg.Done()
		result.Albums, _ = s.deezer.albumList(ctx, "/search/album?"+queryValues(query), 15)
		if result.Albums == nil {
			result.Albums = []models.MusicAlbum{}
		}
	}()
	go func() {
		defer wg.Done()
		result.Playlists, _ = s.deezer.playlistList(ctx, "/search/playlist?"+queryValues(query), 15)
		if result.Playlists == nil {
			result.Playlists = []models.MusicPlaylistDetail{}
		}
	}()
	wg.Wait()
	return result
}

func (s *Service) TrendingArtists(ctx context.Context) []models.MusicArtist {
	items, _ := s.deezer.artistList(ctx, "/chart/0/artists", 20)
	if items == nil {
		return []models.MusicArtist{}
	}
	return items
}

func (s *Service) NewReleases(ctx context.Context) []models.MusicAlbum {
	items, err := s.deezer.albumList(ctx, "/editorial/0/releases", 20)
	if err != nil || len(items) == 0 {
		items, _ = s.deezer.albumList(ctx, "/chart/0/albums", 20)
	}
	if items == nil {
		return []models.MusicAlbum{}
	}
	return items
}

func (s *Service) CuratedPlaylists(ctx context.Context) []models.MusicPlaylistDetail {
	items, err := s.deezer.playlistList(ctx, "/chart/0/playlists", 20)
	if err != nil || len(items) == 0 {
		items, _ = s.deezer.playlistList(ctx, "/editorial/0/selection", 20)
	}
	if items == nil {
		return []models.MusicPlaylistDetail{}
	}
	return items
}

var featuredSections = []struct {
	label string
	query string
	chart bool
}{
	{label: "Top Global & Trending Hits", chart: true},
	{label: "Pop Essentials", query: "Top Pop Hits"},
	{label: "Hip-Hop & Rap Heavyweights", query: "Hip Hop Hits"},
	{label: "Electronic, Dance & EDM", query: "Electronic Dance"},
	{label: "Rock Classics & Alternative", query: "Rock Essentials"},
	{label: "Film & Anime Soundtracks", query: "Hans Zimmer Soundtracks"},
	{label: "Chill, Lofi & Ambient Beats", query: "Lofi Beats Chill"},
}

func (s *Service) Featured(ctx context.Context) map[string][]models.MusicTrack {
	results := make([][]models.MusicTrack, len(featuredSections))
	var wg sync.WaitGroup
	for i, section := range featuredSections {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if section.chart {
				results[i], err = s.deezer.trackList(ctx, "/chart/0/tracks", 25)
			} else {
				results[i], err = s.deezer.searchTracks(ctx, section.query, 15)
			}
			if err != nil {
				results[i] = nil
			}
		}()
	}
	wg.Wait()
	featured := map[string][]models.MusicTrack{}
	for i, section := range featuredSections {
		if len(results[i]) > 0 {
			featured[section.label] = results[i]
		}
	}
	return featured
}

func (s *Service) Genres(ctx context.Context) []models.MusicGenre {
	genres, err := cached(s.deezer.cache, "genres", metadataTTL, func() ([]models.MusicGenre, error) {
		objects, err := s.deezer.list(ctx, "/genre", 0)
		if err != nil {
			return nil, err
		}
		genres := make([]models.MusicGenre, 0, len(objects))
		for _, object := range objects {
			genre := models.MusicGenre{ID: firstString(object, "id"), Name: firstString(object, "name")}
			if genre.ID != "0" {
				genres = append(genres, genre)
			}
		}
		return genres, nil
	})
	if err != nil {
		return []models.MusicGenre{}
	}
	return genres
}

func (s *Service) GenreTracks(ctx context.Context, name string) []models.MusicTrack {
	name = cleanQuery(name)
	if name == "" {
		return []models.MusicTrack{}
	}
	items, _ := s.deezer.searchTracks(ctx, name+" Top Hits", 25)
	return normalizeEmptyTracks(items)
}

func (s *Service) Artist(ctx context.Context, id string) *models.MusicArtistDetails {
	detail, _ := s.deezer.artist(ctx, id)
	return detail
}

func (s *Service) Album(ctx context.Context, id string) *models.MusicAlbum {
	album, _ := s.deezer.album(ctx, id)
	return album
}

func (s *Service) Playlist(ctx context.Context, id string) *models.MusicPlaylistDetail {
	playlist, _ := s.deezer.playlist(ctx, id)
	return playlist
}

func (s *Service) Lyrics(ctx context.Context, trackID string) models.LyricsData {
	if cached, ok := s.lyrics.cache.get(trackID); ok {
		if lyrics, ok := cached.(models.LyricsData); ok {
			return lyrics
		}
	}
	track, err := s.deezer.track(ctx, trackID)
	if err != nil {
		empty := models.EmptyLyrics(trackID)
		s.lyrics.cache.forever(trackID, empty)
		return empty
	}
	return s.lyrics.get(ctx, track)
}
