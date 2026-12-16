package meta

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnimeBanner(t *testing.T) {
	anilist := 0
	mux := http.NewServeMux()
	mux.HandleFunc("GET /lists", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"mal_id":1,"themoviedb_id":{"tv":10}},{"mal_id":2,"themoviedb_id":{"movie":[20,21]}},
			{"mal_id":3,"themoviedb_id":{"tv":30}},{"mal_id":4},{"themoviedb_id":{"tv":50}}]`)
	})
	mux.HandleFunc("GET /tv/10", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"backdrop_path":"/tv.jpg"}`) })
	mux.HandleFunc("GET /movie/20", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"backdrop_path":"/movie.jpg"}`)
	})
	mux.HandleFunc("GET /tv/30", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"backdrop_path":null}`) })
	mux.HandleFunc("POST /anilist", func(w http.ResponseWriter, r *http.Request) {
		anilist++
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(body), `"id":3}`):
			_, _ = io.WriteString(w, `{"data":{"Media":{"bannerImage":"https://anilist/3.jpg"}}}`)
		case strings.Contains(string(body), `"id":4}`):
			_, _ = io.WriteString(w, `{"data":{"Media":{"bannerImage":null}}}`)
		case strings.Contains(string(body), `"id":6}`):
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	c := newClient(srv.URL, "k", "US")
	c.anilistURL = srv.URL + "/anilist"
	if err := c.loadTmdbPaths(t.Context(), srv.URL+"/lists"); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		for id, want := range map[int]string{
			1: imageBase + backdropSize + "/tv.jpg",
			2: imageBase + backdropSize + "/movie.jpg",
			3: "https://anilist/3.jpg",
			4: "",
			5: "",
			6: "",
		} {
			if got := c.animeBanner(t.Context(), id); got != want {
				t.Errorf("banner %d = %q, want %q", id, got, want)
			}
		}
	}
	if anilist != 5 {
		t.Errorf("asked AniList %d times, want 5", anilist)
	}

	if err := c.loadTmdbPaths(t.Context(), srv.URL+"/missing"); err == nil || c.tmdbPaths.Load() == nil {
		t.Errorf("a failed refresh must report an error and keep the old matches, err = %v", err)
	}
}
