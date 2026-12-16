package models

import "encoding/json"

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Avatar      string `json:"avatar,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	HasAccess   bool   `json:"has_access"`
	Settings  json.RawMessage `json:"settings,omitempty" swaggertype:"object"`
	SeenUpdates []string `json:"seen_updates"`
	CreatedAt   int64    `json:"created_at,omitempty"`
}

type Progress struct {
	Watched  float64 `json:"watched"`
	Duration float64 `json:"duration"`
}

type EpisodeProgress struct {
	Season      int      `json:"season"`
	Episode     int      `json:"episode"`
	Progress    Progress `json:"progress"`
	LastUpdated int64    `json:"last_updated"`
}

// ShowProgress is keyed by "s1e1", "s1e2" etc.
type ShowProgress map[string]EpisodeProgress

type WatchlistStatus string

const (
	StatusWatching    WatchlistStatus = "watching"
	StatusWatched     WatchlistStatus = "watched"
	StatusPlanToWatch WatchlistStatus = "plan_to_watch"
	StatusPaused      WatchlistStatus = "paused"
	StatusDropped     WatchlistStatus = "dropped"
)

func (s WatchlistStatus) Valid() bool {
	switch s {
	case StatusWatching, StatusWatched, StatusPlanToWatch, StatusPaused, StatusDropped:
		return true
	}
	return false
}

type WatchlistItem struct {
	ID           string          `json:"id"`
	TmdbID       int             `json:"tmdb_id,omitempty"`
	MalID        int             `json:"mal_id,omitempty"`
	ImdbID       string          `json:"imdb_id,omitempty"`
	Type         string          `json:"type"`
	Title        string          `json:"title"`
	TitleEnglish string          `json:"title_english,omitempty"` // anime only; Title is romaji
	Format       string          `json:"format,omitempty"`        // anime only: tv, movie, ova, ...
	PosterPath   string          `json:"poster_path,omitempty"`
	BackdropPath string          `json:"backdrop_path,omitempty"`
	Status       WatchlistStatus `json:"status"`
	Progress     Progress        `json:"progress"`
	// Pointers so "never set" is distinguishable from season/episode 0.
	LastSeasonWatched  *int         `json:"last_season_watched,omitempty"`
	LastEpisodeWatched *int         `json:"last_episode_watched,omitempty"`
	EpisodesWatched    int          `json:"episodes_watched,omitempty"`
	EpisodesTotal      int          `json:"episodes_total,omitempty"`
	ShowProgress       ShowProgress `json:"show_progress,omitempty"`
	// Plays is how many times the user has finished this. Server-owned: PUT ignores it,
	// the status and /plays endpoints are what move it.
	Plays       int   `json:"plays"`
	LastUpdated int64 `json:"last_updated"`
}

type UpdateProgressRequest struct {
	Progress           *Progress       `json:"progress,omitempty"`
	ShowProgress       ShowProgress    `json:"show_progress,omitempty"`
	LastSeasonWatched  *int            `json:"last_season_watched,omitempty"`
	LastEpisodeWatched *int            `json:"last_episode_watched,omitempty"`
	EpisodesWatched    *int            `json:"episodes_watched,omitempty"`
	EpisodesTotal      *int            `json:"episodes_total,omitempty"`
	Status             WatchlistStatus `json:"status,omitempty"`
	LastUpdated        int64           `json:"last_updated"`
}

type UpdateStatusRequest struct {
	Status WatchlistStatus `json:"status"`
}

type PlaysResponse struct {
	Plays  int             `json:"plays"`
	Status WatchlistStatus `json:"status"`
}

type UpdateUserRequest struct {
	DisplayName *string         `json:"display_name,omitempty"`
	Settings    json.RawMessage `json:"settings,omitempty" swaggertype:"object"`
	SeenUpdate *string `json:"seen_update,omitempty"`
}

type ReviewLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type PaginationMeta struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type WatchlistResponse struct {
	Items      []WatchlistItem `json:"items"`
	Pagination PaginationMeta  `json:"pagination"`
}

type WatchlistQuery struct {
	Page    int
	PerPage int
	Types   []string
	Status  string   // "watching", "watched", "plan_to_watch", "paused", "dropped", or "" for all
	Sort    string   // "last_updated", "title"
	Order   string   // "asc", "desc"
}

type DiscoverItem struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	TitleEnglish string `json:"title_english,omitempty"` // anime only
	Poster       string `json:"poster,omitempty"`
	Background   string `json:"background,omitempty"`
	ImdbRating   string `json:"imdb_rating,omitempty"`
	Year         string `json:"year,omitempty"`
	ReleaseDate  string `json:"release_date,omitempty"`
}

type DiscoverResponse struct {
	Items []DiscoverItem `json:"items"`
}

type DiscoverAllResponse struct {
	PopularMovies  []DiscoverItem `json:"popular_movies"`
	PopularShows   []DiscoverItem `json:"popular_shows"`
	TopRatedMovies []DiscoverItem `json:"top_rated_movies"`
	TopRatedShows  []DiscoverItem `json:"top_rated_shows"`
}

type Trailer struct {
	Source string `json:"source"`
	Type   string `json:"type"`
}

type TrailerStream struct {
	Title string `json:"title"`
	YtID  string `json:"ytId"`
}

type Link struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	URL      string `json:"url"`
}

type BehaviorHints struct {
	DefaultVideoID     *string `json:"defaultVideoId"`
	HasScheduledVideos bool    `json:"hasScheduledVideos"`
}

type Popularities map[string]any

type Episode struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Season     int    `json:"season"`
	Episode    int    `json:"episode"`
	Released   string `json:"released,omitempty"`
	Thumbnail  string `json:"thumbnail,omitempty"`
	Overview   string `json:"overview,omitempty"`
	ImdbRating string `json:"imdbRating,omitempty"`
	Filler bool `json:"filler,omitempty"`
	Recap  bool `json:"recap,omitempty"`
}

type EpisodesResponse struct {
	Items []Episode `json:"items"`
}

type Credit struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Photo     string `json:"photo,omitempty"`
}

type Person struct {
	ID           int            `json:"id"`
	ImdbID       string         `json:"imdb_id,omitempty"`
	Name         string         `json:"name"`
	Biography    string         `json:"biography,omitempty"`
	Birthday     string         `json:"birthday,omitempty"`
	Deathday     string         `json:"deathday,omitempty"`
	PlaceOfBirth string         `json:"place_of_birth,omitempty"`
	KnownFor     string         `json:"known_for,omitempty"`
	Photo        string         `json:"photo,omitempty"`
	Credits      []PersonCredit `json:"credits"`
}

type PersonCredit struct {
	DiscoverItem
	Character string `json:"character,omitempty"`
}

type MovieDetail struct {
	ID             string          `json:"id"`
	ImdbID         string          `json:"imdb_id"`
	MoviedbID      *int            `json:"moviedb_id,omitempty"`
	Type           string          `json:"type"`
	Name           string          `json:"name"`
	Slug           string          `json:"slug,omitempty"`
	Year           string          `json:"year,omitempty"`
	ReleaseInfo    string          `json:"releaseInfo,omitempty"`
	Released       string          `json:"released,omitempty"`
	DvdRelease     *string         `json:"dvdRelease,omitempty"`
	Runtime        string          `json:"runtime,omitempty"`
	Country        string          `json:"country,omitempty"`
	Description    string          `json:"description,omitempty"`
	Genre          []string        `json:"genre,omitempty"`
	Genres         []string        `json:"genres,omitempty"`
	Cast           []string        `json:"cast,omitempty"`
	Credits        []Credit        `json:"credits,omitempty"`
	Director       []string        `json:"director,omitempty"`
	Writer         []string        `json:"writer,omitempty"`
	Awards         string          `json:"awards,omitempty"`
	ImdbRating     string          `json:"imdbRating,omitempty"`
	Popularity     float64         `json:"popularity,omitempty"`
	Popularities   Popularities    `json:"popularities,omitempty"`
	Poster         string          `json:"poster,omitempty"`
	Background     string          `json:"background,omitempty"`
	Logo           string          `json:"logo,omitempty"`
	Trailers       []Trailer       `json:"trailers,omitempty"`
	TrailerStreams []TrailerStream `json:"trailerStreams,omitempty"`
	Videos         []Episode       `json:"videos,omitempty"`
	Links          []Link          `json:"links,omitempty"`
	BehaviorHints  BehaviorHints   `json:"behaviorHints,omitempty"`
	// The franchise a movie belongs to (TMDB's collections), without its movies: /meta/collection/{id} has those.
	Collection *Collection `json:"collection,omitempty"`
}

// Collection is a movie franchise (TMDB collection), such as the Harry Potter films.
type Collection struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Overview   string `json:"overview,omitempty"`
	Poster     string `json:"poster,omitempty"`
	Background string `json:"background,omitempty"`
	// Its movies in release order, unreleased ones last. Only on /meta/collection/{id}.
	Parts []DiscoverItem `json:"parts,omitempty"`
}

type SeriesDetail struct {
	// Everything a movie has, plus the series-only bits below.
	MovieDetail
	Status string `json:"status,omitempty"`
	TvdbID *int   `json:"tvdb_id,omitempty"`
}

type AnimeDetail struct {
	ID          string   `json:"id"` // MAL id
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	EnglishName string   `json:"english_name,omitempty"`
	Format      string   `json:"format,omitempty"` // tv, movie, ova, ona, special, music
	Status      string   `json:"status,omitempty"` // finished_airing, currently_airing, not_yet_aired
	Year        string   `json:"year,omitempty"`
	Released    string   `json:"released,omitempty"`
	Episodes    int      `json:"episodes,omitempty"` // 0 for unknown
	Runtime     string   `json:"runtime,omitempty"`  // per episode
	Description string   `json:"description,omitempty"`
	Genres      []string `json:"genres,omitempty"`
	Studios     []string `json:"studios,omitempty"`
	Score       string   `json:"score,omitempty"`
	Poster      string   `json:"poster,omitempty"`
	Background  string   `json:"background,omitempty"`
	Links       []Link   `json:"links,omitempty"`
}

type MetaDetailResponse struct {
	Meta any `json:"meta"`
}

type SearchResponse struct {
	Items []DiscoverItem `json:"items"`
	Query string         `json:"query"`
	Type  string         `json:"type,omitempty"` // leave empty for mixed results
	// Movie franchises matching the query (mixed and movie searches only), without their movies.
	Collections []Collection `json:"collections,omitempty"`
}

type BulkDeleteRequest struct {
	IDs []string `json:"ids"`
}

type Notification struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Body       string `json:"body,omitempty"`
	PosterPath string `json:"poster_path,omitempty"`
	Link       string `json:"link,omitempty"`
	Read       bool   `json:"read"`
	CreatedAt  int64  `json:"created_at"`
}

type NotificationsResponse struct {
	Items  []Notification `json:"items"`
	Unread int            `json:"unread"`
}

type CalendarEntry struct {
	ID         int64  `json:"id"`
	ItemID     string `json:"item_id"`
	MediaType  string `json:"media_type"` // "tv" or "movie"
	ImdbID     string `json:"imdb_id,omitempty"`
	Title      string `json:"title"`
	PosterPath string `json:"poster_path,omitempty"`
	// Season/Episode are zero for movies.
	Season       int    `json:"season,omitempty"`
	Episode      int    `json:"episode,omitempty"`
	EpisodeTitle string `json:"episode_title,omitempty"`
	ReleaseDate  int64  `json:"release_date"`
	// Released is true once the release date has passed.
	Released bool   `json:"released"`
	Link     string `json:"link,omitempty"`
	UserID   string `json:"-"`
}

type CalendarResponse struct {
	Items []CalendarEntry `json:"items"`
}

type LobbyMember struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
}

type LobbyAction struct {
	Type string      `json:"type"` // "play", "pause", "seek", or "change"
	By   LobbyMember `json:"by"`
	At   int64       `json:"at"`
}

type Lobby struct {
	Code       string        `json:"code"`
	Host       string        `json:"host"`
	ItemID     string        `json:"item_id,omitempty"`
	Season     int           `json:"season,omitzero"`
	Episode    int           `json:"episode,omitzero"`
	Playing    bool          `json:"playing"`
	Position   float64       `json:"position"`
	UpdatedAt  int64         `json:"updated_at"`
	LastAction LobbyAction   `json:"last_action,omitzero"`
	Members    []LobbyMember `json:"members"`
}

type UpdateLobbyRequest struct {
	ItemID   string   `json:"item_id,omitempty"`
	Season   int      `json:"season,omitzero"`
	Episode  int      `json:"episode,omitzero"`
	Playing  *bool    `json:"playing,omitempty"`
	Position *float64 `json:"position,omitempty"`
}
