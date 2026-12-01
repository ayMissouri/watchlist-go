package handlers

import (
	"strings"
	"testing"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

func TestCleanMusicTracks(t *testing.T) {
	empty := ""
	got, err := cleanMusicTracks([]models.MusicTrack{
		{ID: " 1 ", Title: " Song ", Artist: "A", PreviewURL: &empty},
		{ID: "2", Title: "Other", Artist: "B"},
		{ID: "1", Title: "Song again", Artist: "A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "1" || got[0].Title != "Song" || got[1].ID != "2" {
		t.Fatalf("want trimmed, deduped [1 2], got %+v", got)
	}
	if got[0].PreviewURL != nil {
		t.Error("empty preview_url should become nil")
	}

	bad := []models.MusicTrack{
		{Title: "x", Artist: "y"},
		{ID: "1", Artist: "y"},
		{ID: "1", Title: "x"},
		{ID: "1", Title: strings.Repeat("x", musicMaxFieldLen+1), Artist: "y"},
		{ID: "1", Title: "x", Artist: "y", DurationSeconds: -1},
	}
	for _, b := range bad {
		if _, err := cleanMusicTracks([]models.MusicTrack{b}); err == nil {
			t.Errorf("want error for %+v", b)
		}
	}

	if _, err := cleanMusicTracks(make([]models.MusicTrack, musicMaxTracks+1)); err == nil {
		t.Error("want error over the track limit")
	}
}
