package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

// AddMusicPlays stores plays (their tracks' details first). A play the app already uploaded
// (the same client_id) is skipped, so retries are safe.
func (d *DB) AddMusicPlays(ctx context.Context, userID string, plays []models.MusicPlay) error {
	if len(plays) == 0 {
		return nil
	}
	seen := map[string]bool{}
	tracks := []models.MusicTrack{}
	for _, p := range plays {
		if !seen[p.Track.ID] {
			seen[p.Track.ID] = true
			tracks = append(tracks, p.Track)
		}
	}
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := upsertMusicTracks(ctx, tx, tracks); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, p := range plays {
			batch.Queue(`
				INSERT INTO music_plays (user_id, track_id, artists, played_at, listened_ms, completed, counted, source_kind, source_id, device, client_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
				ON CONFLICT (user_id, client_id) DO NOTHING
			`, userID, p.Track.ID, p.Artists, time.UnixMilli(p.PlayedAt), p.ListenedMs, p.Completed, p.Counted, p.SourceKind, p.SourceID, p.Device, p.ClientID)
		}
		return tx.SendBatch(ctx, batch).Close()
	})
}

// ListMusicHistory is the user's counted plays, newest first, started before [before] (ms).
func (d *DB) ListMusicHistory(ctx context.Context, userID string, before int64, limit int) ([]models.MusicHistoryItem, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT `+musicTrackCols+`, (EXTRACT(EPOCH FROM p.played_at) * 1000)::BIGINT, p.listened_ms, p.source_kind, p.source_id
		FROM music_plays p JOIN music_tracks t ON t.id = p.track_id
		WHERE p.user_id = $1 AND p.counted AND p.played_at < $2
		ORDER BY p.played_at DESC
		LIMIT $3
	`, userID, time.UnixMilli(before), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MusicHistoryItem{}
	for rows.Next() {
		var it models.MusicHistoryItem
		t, err := scanMusicTrack(rows, &it.PlayedAt, &it.ListenedMs, &it.SourceKind, &it.SourceID)
		if err != nil {
			return nil, err
		}
		it.MusicTrack = t
		out = append(out, it)
	}
	return out, rows.Err()
}

// The plays in the asked period, as a CTE the stats queries share ($1 user, $2 from, $3 to).
const musicPeriod = `
	WITH period AS (
		SELECT p.*, t.title, t.album, t.cover_url, t.artist
		FROM music_plays p JOIN music_tracks t ON t.id = p.track_id
		WHERE p.user_id = $1 AND p.played_at >= $2 AND p.played_at < $3
	)`

// MusicStats sums up the user's listening from [from] up to [to], with hours and days in
// the time zone [tz] (an IANA name). Top lists hold [top] rows each.
func (d *DB) MusicStats(ctx context.Context, userID string, from, to time.Time, tz *time.Location, top int) (models.MusicStats, error) {
	s := models.MusicStats{
		From: from.UnixMilli(), To: to.UnixMilli(),
		TopTracks: []models.MusicStatsTrack{}, TopArtists: []models.MusicStatsArtist{}, TopAlbums: []models.MusicStatsAlbum{},
		ByHour: make([]int, 24), ByWeekday: make([]int, 7), Days: []models.MusicStatsDay{},
	}
	args := []any{userID, from, to}

	if err := d.Pool.QueryRow(ctx, musicPeriod+`
		SELECT COALESCE(SUM(listened_ms), 0) / 60000,
		       COUNT(*) FILTER (WHERE counted),
		       COUNT(*) FILTER (WHERE NOT counted),
		       COUNT(DISTINCT track_id) FILTER (WHERE counted),
		       (SELECT COUNT(DISTINCT a) FROM period, unnest(artists) a WHERE counted)
		FROM period
	`, args...).Scan(&s.Minutes, &s.Plays, &s.Skips, &s.Tracks, &s.Artists); err != nil {
		return s, err
	}

	rows, err := d.Pool.Query(ctx, musicPeriod+`
		SELECT `+musicTrackCols+`, x.plays, x.ms / 60000
		FROM (
			SELECT track_id, COUNT(*) FILTER (WHERE counted) AS plays, SUM(listened_ms) AS ms
			FROM period GROUP BY track_id
		) x JOIN music_tracks t ON t.id = x.track_id
		WHERE x.plays > 0
		ORDER BY x.plays DESC, x.ms DESC
		LIMIT $4
	`, append(args, top)...)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var row models.MusicStatsTrack
		if row.Track, err = scanMusicTrack(rows, &row.Plays, &row.Minutes); err != nil {
			rows.Close()
			return s, err
		}
		s.TopTracks = append(s.TopTracks, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, err
	}

	// An artist's picture is the cover of the song of theirs played most recently (the app swaps
	// in their photo). Skips don't count for it, or for an album's artist and cover below.
	rows, err = d.Pool.Query(ctx, musicPeriod+`
		SELECT a, (array_agg(cover_url ORDER BY played_at DESC) FILTER (WHERE counted))[1],
		       COUNT(*) FILTER (WHERE counted) AS plays, SUM(listened_ms) / 60000
		FROM period, unnest(artists) a
		GROUP BY a
		HAVING COUNT(*) FILTER (WHERE counted) > 0
		ORDER BY plays DESC, SUM(listened_ms) DESC
		LIMIT $4
	`, append(args, top)...)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var row models.MusicStatsArtist
		if err := rows.Scan(&row.Name, &row.CoverURL, &row.Plays, &row.Minutes); err != nil {
			rows.Close()
			return s, err
		}
		s.TopArtists = append(s.TopArtists, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, err
	}

	rows, err = d.Pool.Query(ctx, musicPeriod+`
		SELECT album, (array_agg(artist ORDER BY played_at DESC) FILTER (WHERE counted))[1],
		       (array_agg(cover_url ORDER BY played_at DESC) FILTER (WHERE counted))[1],
		       COUNT(*) FILTER (WHERE counted) AS plays, SUM(listened_ms) / 60000
		FROM period
		WHERE album <> ''
		GROUP BY album
		HAVING COUNT(*) FILTER (WHERE counted) > 0
		ORDER BY plays DESC, SUM(listened_ms) DESC
		LIMIT $4
	`, append(args, top)...)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var row models.MusicStatsAlbum
		if err := rows.Scan(&row.Title, &row.Artist, &row.CoverURL, &row.Plays, &row.Minutes); err != nil {
			rows.Close()
			return s, err
		}
		s.TopAlbums = append(s.TopAlbums, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, err
	}

	// When: minutes by local hour, weekday (ISO, Monday 1) and day.
	rows, err = d.Pool.Query(ctx, musicPeriod+`
		SELECT to_char(played_at AT TIME ZONE $4, 'YYYY-MM-DD') AS day,
		       EXTRACT(HOUR FROM played_at AT TIME ZONE $4)::INT,
		       EXTRACT(ISODOW FROM played_at AT TIME ZONE $4)::INT,
		       SUM(listened_ms)
		FROM period
		GROUP BY 1, 2, 3
		ORDER BY 1
	`, append(args, tz.String())...)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	days := map[string]int64{}
	order := []string{}
	byHour, byWeekday := make([]int64, 24), make([]int64, 7)
	for rows.Next() {
		var day string
		var hour, weekday int
		var ms int64
		if err := rows.Scan(&day, &hour, &weekday, &ms); err != nil {
			return s, err
		}
		if _, ok := days[day]; !ok {
			order = append(order, day)
		}
		days[day] += ms
		byHour[hour] += ms
		byWeekday[weekday-1] += ms
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	for i, ms := range byHour {
		s.ByHour[i] = int(ms / 60000)
	}
	for i, ms := range byWeekday {
		s.ByWeekday[i] = int(ms / 60000)
	}
	for _, day := range order {
		s.Days = append(s.Days, models.MusicStatsDay{Date: day, Minutes: int(days[day] / 60000)})
	}
	return s, nil
}
