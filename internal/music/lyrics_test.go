package music

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

func TestCleanLyricsNameAndParseLRC(t *testing.T) {
	got := cleanLyricsName("  Song (Deluxe) [Remastered] - Live feat. Someone")
	if got != "Song" {
		t.Errorf("clean name = %q", got)
	}
	lines := parseLRC("[00:12.34]Second\r\nnot lyrics\n[00:02.50]First\n[01:00]Last")
	if len(lines) != 3 || lines[0].TimestampMs != 2500 || lines[0].Text != "First" ||
		lines[1].TimestampMs != 12340 || lines[2].TimestampMs != 60000 {
		t.Fatalf("bad LRC parse: %+v", lines)
	}
}

func TestLyricsExactThenCleanedLookup(t *testing.T) {
	var calls atomic.Int32
	lrclib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("User-Agent") != "VyseTV/1.0.0" {
			t.Errorf("wrong Lrclib UA: %q", r.Header.Get("User-Agent"))
		}
		switch calls.Load() {
		case 1:
			if r.URL.Path != "/api/get" || r.URL.Query().Get("album_name") != "Album" || r.URL.Query().Get("duration") != "100" {
				t.Errorf("exact query: %s", r.URL.RawQuery)
			}
			writeJSON(t, w, map[string]any{"plainLyrics": ""})
		case 2:
			query := r.URL.Query()
			if query.Get("artist_name") != "Artist" || query.Get("track_name") != "Song" || query.Get("album_name") != "" || query.Get("duration") != "" {
				t.Errorf("cleaned query: %s", r.URL.RawQuery)
			}
			writeJSON(t, w, map[string]any{"syncedLyrics": "[00:01.00]Hello", "plainLyrics": "Hello"})
		default:
			t.Errorf("unexpected extra request: %s", r.URL)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer lrclib.Close()
	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"id": 1, "title": "Song (Deluxe)", "artist": "Artist feat. Other", "album": "Album", "duration": 100,
		})
	}))
	defer deezer.Close()

	service := testService(deezer.URL, lrclib.URL)
	got := service.Lyrics(t.Context(), "1")
	if !got.IsSynced || got.PlainLyrics != "Hello" || len(got.SyncedLines) != 1 || got.SyncedLines[0].TimestampMs != 1000 {
		t.Fatalf("unexpected lyrics: %+v", got)
	}
	if calls.Load() != 2 {
		t.Errorf("Lrclib calls = %d", calls.Load())
	}
	if cached := service.Lyrics(t.Context(), "1"); !cached.IsSynced || calls.Load() != 2 {
		t.Error("lyrics should be cached forever per process")
	}
}

func TestLyricsSearchFallbackAndFailureCache(t *testing.T) {
	var calls atomic.Int32
	lrclib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/api/search" {
			if r.URL.Query().Get("q") != "Artist Song" {
				t.Errorf("search query: %s", r.URL.RawQuery)
			}
			writeJSON(t, w, []any{map[string]any{"plainLyrics": "Words"}})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer lrclib.Close()
	client := newLyricsClient()
	client.baseURL = lrclib.URL
	track := models.MusicTrack{ID: "2", Title: "Song", Artist: "Artist", Album: "Single"}
	got := client.get(t.Context(), track)
	if got.IsSynced || got.PlainLyrics != "Words" || got.SyncedLines == nil {
		t.Fatalf("search fallback: %+v", got)
	}

	failing := newLyricsClient()
	failing.baseURL = lrclib.URL + "/missing"
	before := calls.Load()
	for range 2 {
		got := failing.get(t.Context(), models.MusicTrack{ID: "3", Title: "None", Artist: "None"})
		if got.IsSynced || got.PlainLyrics != "" || got.SyncedLines == nil || !strings.Contains(got.TrackID, "3") {
			t.Errorf("empty lyrics: %+v", got)
		}
	}
	if calls.Load() != before+3 {
		t.Errorf("failure should be cached: before %d after %d", before, calls.Load())
	}
}
