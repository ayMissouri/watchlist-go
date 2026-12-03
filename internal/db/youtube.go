package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

// AddYoutubeEvents stores events. One already uploaded (the same client_id) is skipped, so
// retries are safe.
func (d *DB) AddYoutubeEvents(ctx context.Context, userID string, events []models.YoutubeEvent) error {
	if len(events) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		// One upload at a time per user: devices read events by id, and two uploads committing
		// out of order would let a device's cursor pass events it never saw.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('youtube:' || $1, 0))`, userID); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, e := range events {
			batch.Queue(`
				INSERT INTO youtube_events (user_id, kind, video_id, channel_id, topic, progress, position_seconds, details, source, device, happened_at, client_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
				ON CONFLICT (user_id, client_id) DO NOTHING
			`, userID, e.Kind, e.VideoID, e.ChannelID, e.Topic, e.Progress, e.PositionSeconds, e.Details, e.Source, e.Device, time.UnixMilli(e.HappenedAt), e.ClientID)
		}
		return tx.SendBatch(ctx, batch).Close()
	})
}

const youtubeEventCols = `id, client_id, kind, video_id, channel_id, topic, progress, position_seconds, details, source, device, (EXTRACT(EPOCH FROM happened_at) * 1000)::BIGINT`

func (d *DB) youtubeEvents(ctx context.Context, sql string, args ...any) ([]models.YoutubeEvent, error) {
	rows, err := d.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.YoutubeEvent{}
	for rows.Next() {
		var e models.YoutubeEvent
		if err := rows.Scan(&e.ID, &e.ClientID, &e.Kind, &e.VideoID, &e.ChannelID, &e.Topic, &e.Progress, &e.PositionSeconds, &e.Details, &e.Source, &e.Device, &e.HappenedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListYoutubeEvents is what happened after the event [after], oldest first. What came before the
// last reset is left out: that is what makes it one.
func (d *DB) ListYoutubeEvents(ctx context.Context, userID string, after int64, limit int) ([]models.YoutubeEvent, error) {
	return d.youtubeEvents(ctx, `
		SELECT `+youtubeEventCols+` FROM youtube_events
		WHERE user_id = $1 AND id > $2
		  AND id >= COALESCE((SELECT MAX(id) FROM youtube_events WHERE user_id = $1 AND kind = 'reset'), 0)
		ORDER BY id
		LIMIT $3
	`, userID, after, limit)
}

// ListYoutubeSubscriptions is each channel whose latest event is a subscribe, newest first.
func (d *DB) ListYoutubeSubscriptions(ctx context.Context, userID string) ([]models.YoutubeEvent, error) {
	return d.youtubeEvents(ctx, `
		SELECT `+youtubeEventCols+` FROM (
			SELECT DISTINCT ON (channel_id) * FROM youtube_events
			WHERE user_id = $1 AND kind IN ('subscribe', 'unsubscribe')
			ORDER BY channel_id, happened_at DESC, id DESC
		) latest
		WHERE kind = 'subscribe'
		ORDER BY happened_at DESC, id DESC
	`, userID)
}

// ListYoutubeRatings is each video the user likes or dislikes, newest first. What was imported
// from YouTube only trains the recommendations.
func (d *DB) ListYoutubeRatings(ctx context.Context, userID string) ([]models.YoutubeEvent, error) {
	return d.youtubeEvents(ctx, `
		SELECT `+youtubeEventCols+` FROM (
			SELECT DISTINCT ON (video_id) * FROM youtube_events
			WHERE user_id = $1 AND kind IN ('like', 'dislike', 'unrate') AND source = 'awatch'
			ORDER BY video_id, happened_at DESC, id DESC
		) latest
		WHERE kind <> 'unrate'
		ORDER BY happened_at DESC, id DESC
		LIMIT 5000
	`, userID)
}

// ListYoutubeHistory is each video watched in awatch, where it was left, newest first, left
// before [before] (ms).
func (d *DB) ListYoutubeHistory(ctx context.Context, userID string, before int64, limit int) ([]models.YoutubeEvent, error) {
	return d.youtubeEvents(ctx, `
		SELECT `+youtubeEventCols+` FROM (
			SELECT DISTINCT ON (video_id) * FROM youtube_events
			WHERE user_id = $1 AND kind = 'watch' AND source = 'awatch'
			ORDER BY video_id, happened_at DESC, id DESC
		) latest
		WHERE happened_at < $2
		ORDER BY happened_at DESC, id DESC
		LIMIT $3
	`, userID, time.UnixMilli(before), limit)
}

// DeleteYoutubeHistory forgets the watches of one video, or of every video when [videoID] is empty.
func (d *DB) DeleteYoutubeHistory(ctx context.Context, userID, videoID string) error {
	_, err := d.Pool.Exec(ctx, `
		DELETE FROM youtube_events
		WHERE user_id = $1 AND kind = 'watch' AND source = 'awatch' AND ($2 = '' OR video_id = $2)
	`, userID, videoID)
	return err
}
