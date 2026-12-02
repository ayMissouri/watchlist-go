package db

import (
	"os"
	"testing"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
	"github.com/ayMissouri/watchlist-go.git/migrations"
)

// Needs a throwaway Postgres: TEST_DATABASE_URL=postgres://... go test ./internal/db
// (it runs the migrations and adds its own user). Skipped without one.
func TestMusicPlays(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	d, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Pool.Close()
	if err := d.Migrate(ctx, migrations.FS); err != nil {
		t.Fatal(err)
	}
	user := "music-plays-test"
	if _, err := d.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(ctx, `INSERT INTO users (id, username) VALUES ($1, 'test')`, user); err != nil {
		t.Fatal(err)
	}

	london, _ := time.LoadLocation("Europe/London")
	day := time.Date(2026, 6, 1, 23, 30, 0, 0, time.UTC) // 00:30 on 2 June in London (BST)
	wap := models.MusicTrack{ID: "-tmSSWl-ZoA", Title: "WAP", Artist: "Cardi B", Album: "WAP", DurationSeconds: 188}
	up := models.MusicTrack{ID: "NpmiWCyIfBo", Title: "Up", Artist: "Cardi B", Album: "Up", DurationSeconds: 157}
	plays := []models.MusicPlay{
		{ClientID: "1", Track: wap, Artists: []string{"Cardi B", "Megan Thee Stallion"}, PlayedAt: day.UnixMilli(), ListenedMs: 188_000, Completed: true, Counted: true, SourceKind: "album", SourceID: "MPREb_1"},
		{ClientID: "2", Track: wap, Artists: []string{"Cardi B", "Megan Thee Stallion"}, PlayedAt: day.Add(4 * time.Minute).UnixMilli(), ListenedMs: 120_000, Counted: true},
		{ClientID: "3", Track: up, Artists: []string{"Cardi B"}, PlayedAt: day.Add(8 * time.Minute).UnixMilli(), ListenedMs: 5_000},
		// A skip of another song on WAP's album, played last: it mustn't become the album's artist.
		{ClientID: "4", Track: models.MusicTrack{ID: "aaaaaaaaaaa", Title: "Other", Artist: "Someone Else", Album: "WAP"}, Artists: []string{"Someone Else"}, PlayedAt: day.Add(9 * time.Minute).UnixMilli(), ListenedMs: 2_000},
	}
	if err := d.AddMusicPlays(ctx, user, plays); err != nil {
		t.Fatal(err)
	}
	// Uploading the same plays again stores nothing new.
	if err := d.AddMusicPlays(ctx, user, plays); err != nil {
		t.Fatal(err)
	}

	history, err := d.ListMusicHistory(ctx, user, day.Add(time.Hour).UnixMilli(), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].ListenedMs != 120_000 || history[1].SourceKind != "album" {
		t.Fatalf("history: want the two counted plays, newest first, got %+v", history)
	}

	s, err := d.MusicStats(ctx, user, day.Add(-time.Hour), day.Add(time.Hour), london, 10)
	if err != nil {
		t.Fatal(err)
	}
	if s.Plays != 2 || s.Skips != 2 || s.Tracks != 1 || s.Artists != 2 || s.Minutes != 5 {
		t.Errorf("totals: got plays %d skips %d tracks %d artists %d minutes %d", s.Plays, s.Skips, s.Tracks, s.Artists, s.Minutes)
	}
	if len(s.TopTracks) != 1 || s.TopTracks[0].Track.ID != wap.ID || s.TopTracks[0].Plays != 2 {
		t.Errorf("top tracks: got %+v", s.TopTracks)
	}
	if len(s.TopArtists) != 2 || s.TopArtists[0].Name != "Cardi B" || s.TopArtists[0].Plays != 2 {
		t.Errorf("top artists: got %+v", s.TopArtists)
	}
	if len(s.TopAlbums) != 1 || s.TopAlbums[0].Title != "WAP" || s.TopAlbums[0].Artist != "Cardi B" {
		t.Errorf("top albums: got %+v", s.TopAlbums)
	}
	// Local time: just after midnight on Tuesday 2 June.
	if len(s.Days) != 1 || s.Days[0].Date != "2026-06-02" || s.ByHour[0] != 5 || s.ByWeekday[1] != 5 {
		t.Errorf("when: got days %+v, hour 0 = %d, Tuesday = %d", s.Days, s.ByHour[0], s.ByWeekday[1])
	}
}
