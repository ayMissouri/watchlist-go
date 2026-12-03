package handlers

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

func TestCleanYoutubeEvent(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	watch := models.YoutubeEvent{
		ClientID: " a ", Kind: "watch", VideoID: "dQw4w9WgXcQ", Progress: .5, PositionSeconds: 100,
		HappenedAt: now.UnixMilli(), Details: models.YoutubeDetails{Title: "A video", DurationSeconds: 200},
	}
	e, err := cleanYoutubeEvent(watch, now)
	if err != nil || e.ClientID != "a" || e.Source != "awatch" {
		t.Fatalf("a good watch: got %+v, %v", e, err)
	}
	bad := map[string]func(*models.YoutubeEvent){
		"no client id":    func(e *models.YoutubeEvent) { e.ClientID = " " },
		"unknown kind":    func(e *models.YoutubeEvent) { e.Kind = "explode" },
		"no video":        func(e *models.YoutubeEvent) { e.VideoID = "" },
		"a bad video id":  func(e *models.YoutubeEvent) { e.VideoID = "../../x" },
		"no channel":      func(e *models.YoutubeEvent) { e.Kind = "subscribe" },
		"no topic":        func(e *models.YoutubeEvent) { e.Kind = "search" },
		"a bad source":    func(e *models.YoutubeEvent) { e.Source = "elsewhere" },
		"the future":      func(e *models.YoutubeEvent) { e.HappenedAt = now.Add(2 * time.Hour).UnixMilli() },
		"too much":        func(e *models.YoutubeEvent) { e.Progress = 1.1 },
		"not a number":    func(e *models.YoutubeEvent) { e.Progress = math.NaN() },
		"a NUL":           func(e *models.YoutubeEvent) { e.Details.Title = "a\x00b" },
		"a long title":    func(e *models.YoutubeEvent) { e.Details.Title = strings.Repeat("a", 501) },
		"too many tags":   func(e *models.YoutubeEvent) { e.Details.Tags = make([]string, 51) },
		"a negative spot": func(e *models.YoutubeEvent) { e.PositionSeconds = -1 },
	}
	for name, change := range bad {
		e := watch
		change(&e)
		if _, err := cleanYoutubeEvent(e, now); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
