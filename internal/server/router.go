package server

import (
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	_ "github.com/ayMissouri/watchlist-go.git/docs"
	"github.com/ayMissouri/watchlist-go.git/internal/calendar"
	"github.com/ayMissouri/watchlist-go.git/internal/claude"
	"github.com/ayMissouri/watchlist-go.git/internal/db"
	"github.com/ayMissouri/watchlist-go.git/internal/gemini"
	"github.com/ayMissouri/watchlist-go.git/internal/handlers"
	"github.com/ayMissouri/watchlist-go.git/internal/lobby"
	"github.com/ayMissouri/watchlist-go.git/internal/meta"
	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
	"github.com/ayMissouri/watchlist-go.git/internal/music"
	"github.com/ayMissouri/watchlist-go.git/internal/tracking"
)

func NewRouter(database *db.DB, metaClient *meta.Client) http.Handler {
	r := chi.NewRouter()

	// The usual chi stack, applied to everything.
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	r.Use(middleware.CORS)

	tracker := tracking.NewService(database, metaClient)
	calendarSvc := calendar.NewService(database, metaClient)

	authHandler := &handlers.AuthHandler{DB: database, Tracker: tracker}
	wlHandler := &handlers.WatchlistHandler{DB: database, Tracker: tracker, Calendar: calendarSvc, Types: []string{"tv", "movie"}}
	animeWLHandler := &handlers.WatchlistHandler{DB: database, Tracker: tracker, Types: []string{"anime"}}
	notifHandler := &handlers.NotificationsHandler{DB: database, Calendar: calendarSvc}
	discoverHandler := &handlers.DiscoverHandler{
		Meta:    metaClient,
		Tracker: tracker,
	}
	eventsHandler := &handlers.EventsHandler{DB: database, Tracker: tracker}
	statsHandler := &handlers.StatsHandler{Tracker: tracker}
	calendarHandler := &handlers.CalendarHandler{
		DB:       database,
		Calendar: calendarSvc,
	}
	lobbyHandler := &handlers.LobbyHandler{DB: database, Lobbies: lobby.NewManager()}
	musicHandler := &handlers.MusicHandler{DB: database}
	youtubeHandler := &handlers.YoutubeHandler{DB: database}
	musicBrowseHandler := &handlers.MusicBrowseHandler{Service: music.NewService()}

	var amiModel handlers.AMIModel
	if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
		amiModel = claude.NewClient(key)
	} else {
		amiModel = gemini.NewClient(os.Getenv("GEMINI_API_KEY"))
	}
	amiHandler := handlers.NewAMIHandler(database, amiModel)

	r.With(middleware.RequireAuth).Get("/lobbies/{code}/stream", lobbyHandler.Stream)
	r.With(middleware.RequireAuth).Get("/me/music/connect", (&handlers.MusicConnectHandler{}).Connect)
	r.With(middleware.RequireAuth).Post("/ami", amiHandler.Generate)

	r.Group(func(r chi.Router) {
		r.Use(chimiddleware.Timeout(30 * time.Second))

		if os.Getenv("ENV") != "production" {
			r.Get("/swagger/*", httpSwagger.Handler(
				httpSwagger.URL("/swagger/doc.json"),
			))
		}

		r.Get("/health", handlers.Health(database))
		r.Get("/tv", authHandler.TVPage)

		// Public auth routes
		r.Route("/auth", func(r chi.Router) {
			r.Get("/login", authHandler.Login)
			r.Get("/callback", authHandler.Callback)
			r.Post("/review-login", authHandler.ReviewLogin)
			r.Post("/tv", authHandler.TVStart)
			r.Post("/tv/poll", authHandler.TVPoll)

			r.With(middleware.RequireAuth).Get("/me", authHandler.Me)
			r.With(middleware.RequireAuth).Patch("/me", authHandler.UpdateMe)
			r.With(middleware.RequireAuth).Get("/youtube", authHandler.YoutubeToken)
			r.With(middleware.RequireAuth).Put("/youtube", authHandler.SetYoutubeToken)
			r.With(middleware.RequireAuth).Delete("/youtube", authHandler.DeleteYoutubeToken)
		})

		r.Route("/watchlist", watchlistRoutes(wlHandler))
		r.Route("/anime/watchlist", watchlistRoutes(animeWLHandler))

		r.Route("/notifications", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Get("/", notifHandler.GetAll)
			r.Patch("/read-all", notifHandler.MarkAllRead)
			r.Patch("/{id}/read", notifHandler.MarkRead)
		})

		r.Route("/calendar", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Get("/", calendarHandler.GetAll)
			r.Post("/refresh", calendarHandler.Refresh)
		})

		r.Route("/stats", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Get("/", statsHandler.Profile)
			r.Get("/wrapped", statsHandler.Wrapped)
		})

		r.Route("/events", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Get("/", eventsHandler.List)
			r.Post("/", eventsHandler.Record)
		})

		r.Route("/lobbies", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Post("/", lobbyHandler.Create)
			r.Post("/{code}/state", lobbyHandler.Update)
		})

		// Public browse routes
		r.Route("/music", func(r chi.Router) {
			r.Get("/search", musicBrowseHandler.Search)
			r.Get("/featured", musicBrowseHandler.Featured)
			r.Get("/trending-artists", musicBrowseHandler.TrendingArtists)
			r.Get("/new-releases", musicBrowseHandler.NewReleases)
			r.Get("/curated-playlists", musicBrowseHandler.CuratedPlaylists)
			r.Get("/genres", musicBrowseHandler.Genres)
			r.Get("/genre-tracks", musicBrowseHandler.GenreTracks)
			r.Get("/artist/{id}", musicBrowseHandler.Artist)
			r.Get("/album/{id}", musicBrowseHandler.Album)
			r.Get("/playlist/{id}", musicBrowseHandler.Playlist)
			r.Get("/track/{id}/lyrics", musicBrowseHandler.Lyrics)
		})

		r.Route("/me/music", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Get("/playlists", musicHandler.ListPlaylists)
			r.Post("/playlists", musicHandler.CreatePlaylist)
			r.Get("/playlists/{id}", musicHandler.GetPlaylist)
			r.Patch("/playlists/{id}", musicHandler.UpdatePlaylist)
			r.Delete("/playlists/{id}", musicHandler.DeletePlaylist)
			r.Post("/playlists/{id}/tracks", musicHandler.AddPlaylistTracks)
			r.Delete("/playlists/{id}/tracks/{trackId}", musicHandler.RemovePlaylistTrack)
			r.Put("/playlists/{id}/order", musicHandler.ReorderPlaylist)

			r.Get("/likes", musicHandler.ListLikes)
			r.Put("/likes/{trackId}", musicHandler.Like)
			r.Delete("/likes/{trackId}", musicHandler.Unlike)

			r.Get("/library", musicHandler.ListLibrary)
			r.Put("/library/{kind}/{id}", musicHandler.SaveToLibrary)
			r.Delete("/library/{kind}/{id}", musicHandler.RemoveFromLibrary)

			r.Post("/plays", musicHandler.RecordPlays)
			r.Get("/history", musicHandler.History)
			r.Get("/stats", musicHandler.Stats)
		})

		r.Route("/me/youtube", func(r chi.Router) {
			r.Use(middleware.RequireAuth)

			r.Post("/events", youtubeHandler.RecordEvents)
			r.Get("/events", youtubeHandler.Events)
			r.Get("/subscriptions", youtubeHandler.Subscriptions)
			r.Get("/ratings", youtubeHandler.Ratings)
			r.Get("/history", youtubeHandler.History)
			r.Delete("/history", youtubeHandler.DeleteHistory)
			r.Delete("/history/{videoId}", youtubeHandler.DeleteHistory)
		})

		r.Route("/discover", func(r chi.Router) {
			r.Use(middleware.OptionalAuth)

			r.Get("/", discoverHandler.Discover)
			r.Get("/all", discoverHandler.DiscoverAll)
		})

		r.Route("/meta", func(r chi.Router) {
			r.Use(middleware.OptionalAuth)

			r.Get("/movie/{id}", discoverHandler.MovieDetail)
			r.Get("/series/{id}", discoverHandler.SeriesDetail)
			r.Get("/anime/{id}", discoverHandler.AnimeDetail)
			r.Get("/anime/{id}/episodes", discoverHandler.AnimeEpisodes)
			r.Get("/person/{id}", discoverHandler.PersonDetail)
			r.Get("/collection/{id}", discoverHandler.CollectionDetail)
			r.Get("/{type}/{id}/recommendations", discoverHandler.Recommendations)
		})

		r.With(middleware.OptionalAuth).Get("/search", discoverHandler.Search)
	})

	return r
}

func watchlistRoutes(h *handlers.WatchlistHandler) func(chi.Router) {
	return func(r chi.Router) {
		r.Use(middleware.RequireAuth)

		r.Get("/", h.GetAll)
		r.Put("/{id}", h.Upsert)
		r.Get("/{id}", h.GetOne)
		r.Patch("/{id}/progress", h.UpdateProgress)
		r.Patch("/{id}/status", h.UpdateStatus)
		r.Post("/{id}/plays", h.AddPlay)
		r.Delete("/{id}/plays", h.RemovePlay)
		r.Delete("/{id}", h.Delete)
		r.Delete("/", h.BulkDelete)
	}
}
