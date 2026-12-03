package db

import (
	"os"
	"testing"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
	"github.com/ayMissouri/watchlist-go.git/migrations"
)

// Needs a throwaway Postgres, like TestMusicPlays.
func TestYoutubeEvents(t *testing.T) {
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
	user := "youtube-events-test"
	if _, err := d.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(ctx, `INSERT INTO users (id, username) VALUES ($1, 'test')`, user); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) int64 { return start.Add(time.Duration(minutes) * time.Minute).UnixMilli() }
	add := func(events ...models.YoutubeEvent) {
		t.Helper()
		for i := range events {
			if events[i].Source == "" {
				events[i].Source = "awatch"
			}
		}
		if err := d.AddYoutubeEvents(ctx, user, events); err != nil {
			t.Fatal(err)
		}
	}
	kinds := func(items []models.YoutubeEvent, err error) (out string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range items {
			out += e.ClientID + " "
		}
		return out
	}
	expect := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}

	add(
		models.YoutubeEvent{ClientID: "w1", Kind: "watch", VideoID: "aaaaaaaaaaa", Progress: .2, PositionSeconds: 20, HappenedAt: at(1), Details: models.YoutubeDetails{Title: "A", Tags: []string{"x"}}},
		models.YoutubeEvent{ClientID: "w2", Kind: "watch", VideoID: "bbbbbbbbbbb", Progress: 1, HappenedAt: at(2)},
		models.YoutubeEvent{ClientID: "w3", Kind: "watch", VideoID: "aaaaaaaaaaa", Progress: .9, PositionSeconds: 90, HappenedAt: at(3)},
		models.YoutubeEvent{ClientID: "yt:w", Kind: "watch", VideoID: "ccccccccccc", Progress: 1, HappenedAt: at(4), Source: "youtube"},
		models.YoutubeEvent{ClientID: "l1", Kind: "like", VideoID: "aaaaaaaaaaa", HappenedAt: at(4)},
		models.YoutubeEvent{ClientID: "l2", Kind: "dislike", VideoID: "bbbbbbbbbbb", HappenedAt: at(5)},
		models.YoutubeEvent{ClientID: "s1", Kind: "subscribe", ChannelID: "UC1", HappenedAt: at(5)},
		models.YoutubeEvent{ClientID: "s2", Kind: "subscribe", ChannelID: "UC2", HappenedAt: at(6)},
	)
	add(models.YoutubeEvent{ClientID: "w1", Kind: "watch", VideoID: "ddddddddddd", HappenedAt: at(9)}) // a retry
	expect("history", kinds(d.ListYoutubeHistory(ctx, user, at(60), 10)), "w3 w2 ")
	expect("ratings", kinds(d.ListYoutubeRatings(ctx, user)), "l2 l1 ")

	// An unsubscribe that happened before the subscribe, uploaded late by an offline device.
	add(
		models.YoutubeEvent{ClientID: "u1", Kind: "unsubscribe", ChannelID: "UC1", HappenedAt: at(2)},
		models.YoutubeEvent{ClientID: "u2", Kind: "unsubscribe", ChannelID: "UC2", HappenedAt: at(7)},
		models.YoutubeEvent{ClientID: "l3", Kind: "unrate", VideoID: "bbbbbbbbbbb", HappenedAt: at(8)},
	)
	expect("subscriptions", kinds(d.ListYoutubeSubscriptions(ctx, user)), "s1 ")
	expect("ratings after unrate", kinds(d.ListYoutubeRatings(ctx, user)), "l1 ")

	all, err := d.ListYoutubeEvents(ctx, user, 0, 100)
	expect("events", kinds(all, err), "w1 w2 w3 yt:w l1 l2 s1 s2 u1 u2 l3 ")
	if all[0].Details.Title != "A" || all[0].HappenedAt != at(1) || all[0].PositionSeconds != 20 {
		t.Errorf("details: got %+v", all[0])
	}
	expect("events after a cursor", kinds(d.ListYoutubeEvents(ctx, user, all[8].ID, 100)), "u2 l3 ")

	add(models.YoutubeEvent{ClientID: "r", Kind: "reset", HappenedAt: at(10)}, models.YoutubeEvent{ClientID: "q", Kind: "search", Topic: "go", HappenedAt: at(11)})
	expect("events after a reset", kinds(d.ListYoutubeEvents(ctx, user, 0, 100)), "r q ")
	expect("a reset keeps the history", kinds(d.ListYoutubeHistory(ctx, user, at(60), 10)), "w3 w2 ")

	if err := d.DeleteYoutubeHistory(ctx, user, "aaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	expect("one video forgotten", kinds(d.ListYoutubeHistory(ctx, user, at(60), 10)), "w2 ")
	if err := d.DeleteYoutubeHistory(ctx, user, ""); err != nil {
		t.Fatal(err)
	}
	expect("history cleared", kinds(d.ListYoutubeHistory(ctx, user, at(60), 10)), "")
}
