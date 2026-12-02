package handlers

import (
	"strings"
	"testing"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

func TestCountsAsPlay(t *testing.T) {
	play := func(seconds int, listenedMs int64, completed bool) models.MusicPlay {
		return models.MusicPlay{Track: models.MusicTrack{DurationSeconds: seconds}, ListenedMs: listenedMs, Completed: completed}
	}
	cases := []struct {
		name string
		play models.MusicPlay
		want bool
	}{
		{"half of a short song", play(180, 90_000, false), true},
		{"just under half", play(180, 89_999, false), false},
		{"four minutes of a long one", play(1200, 240_000, false), true},
		{"unknown length, 30 seconds", play(0, 30_000, false), true},
		{"unknown length, 29 seconds", play(0, 29_999, false), false},
		{"a 20 second song played through", play(20, 20_000, true), true},
		{"a 20 second song, not finished", play(20, 19_000, false), false},
		{"skipped after a second", play(200, 1_000, false), false},
	}
	for _, c := range cases {
		if got := countsAsPlay(c.play); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCleanMusicPlay(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	good := models.MusicPlay{
		ClientID:   " abc ",
		Track:      models.MusicTrack{ID: "-tmSSWl-ZoA", Title: "WAP", Artist: "Cardi B & Megan Thee Stallion", DurationSeconds: 188},
		Artists:    []string{" Cardi B ", "Megan Thee Stallion", "Cardi B", ""},
		PlayedAt:   now.Add(-time.Hour).UnixMilli(),
		ListenedMs: 120_000,
		SourceKind: "album",
		SourceID:   "MPREb_1",
	}
	p, err := cleanMusicPlay(good, now)
	if err != nil {
		t.Fatal(err)
	}
	if p.ClientID != "abc" || !p.Counted || strings.Join(p.Artists, "|") != "Cardi B|Megan Thee Stallion" {
		t.Fatalf("want trimmed, counted, deduped artists, got %+v", p)
	}

	noArtists := good
	noArtists.Artists = nil
	if p, _ := cleanMusicPlay(noArtists, now); len(p.Artists) != 1 || p.Artists[0] != good.Track.Artist {
		t.Errorf("no artists should fall back to the track's, got %v", p.Artists)
	}

	bad := []func(*models.MusicPlay){
		func(p *models.MusicPlay) { p.ClientID = "" },
		func(p *models.MusicPlay) { p.Track.ID = "" },
		func(p *models.MusicPlay) { p.PlayedAt = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli() },
		func(p *models.MusicPlay) { p.PlayedAt = now.Add(2 * time.Hour).UnixMilli() },
		func(p *models.MusicPlay) { p.ListenedMs = -1 },
		func(p *models.MusicPlay) { p.SourceKind = "somewhere" },
		func(p *models.MusicPlay) {
			p.Artists = make([]string, musicMaxArtists+1)
			for i := range p.Artists {
				p.Artists[i] = strings.Repeat("a", i+1)
			}
		},
	}
	for i, change := range bad {
		p := good
		p.Artists = append([]string(nil), good.Artists...)
		change(&p)
		if _, err := cleanMusicPlay(p, now); err == nil {
			t.Errorf("case %d: want an error", i)
		}
	}
}
