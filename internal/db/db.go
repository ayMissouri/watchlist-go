package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

var ErrOtherWatchlist = errors.New("id is used in the other watchlist")

// New opens the pool and pings it once, so a bad DATABASE_URL fails at
// startup instead of on the first request.
func New(ctx context.Context, dsn string) (*DB, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}

	if err = pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("db ping failed: %w", err)
	}

	return &DB{Pool: pool}, nil
}

func (d *DB) Ping(ctx context.Context) error {
	if d.Pool == nil {
		return fmt.Errorf("no database pool")
	}
	return d.Pool.Ping(ctx)
}

func (d *DB) UpsertUser(ctx context.Context, u *models.User) error {
	// Logging in again just refreshes username/avatar instead of tripping over the duplicate id.
	_, err := d.Pool.Exec(ctx, `
		INSERT INTO users (id, username, avatar, has_access)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE
		  SET username   = EXCLUDED.username,
		      avatar     = EXCLUDED.avatar,
		      has_access = EXCLUDED.has_access,
		      updated_at = NOW()
	`, u.ID, u.Username, u.Avatar, u.HasAccess)
	return err
}

func (d *DB) GetUser(ctx context.Context, id string) (*models.User, error) {
	u := &models.User{}
	err := d.Pool.QueryRow(ctx,
		`SELECT id, username, avatar, COALESCE(display_name, ''), has_access, settings, seen_updates,
		        COALESCE((EXTRACT(EPOCH FROM created_at) * 1000)::BIGINT, 0)
		 FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Username, &u.Avatar, &u.DisplayName, &u.HasAccess, &u.Settings, &u.SeenUpdates, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (d *DB) UpdateDisplayName(ctx context.Context, id, name string) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE users SET display_name = NULLIF($2, ''), updated_at = NOW()
		WHERE id = $1
	`, id, name)
	return err
}

func (d *DB) UpdateSettings(ctx context.Context, id string, patch json.RawMessage) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE users SET settings = settings || $2::jsonb, updated_at = NOW()
		WHERE id = $1
	`, id, []byte(patch))
	return err
}

func (d *DB) GetYoutubeToken(ctx context.Context, id string) ([]byte, error) {
	var sealed []byte
	err := d.Pool.QueryRow(ctx, `SELECT youtube_token FROM users WHERE id = $1`, id).Scan(&sealed)
	return sealed, err
}

func (d *DB) SetYoutubeToken(ctx context.Context, id string, sealed []byte) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE users SET youtube_token = $2, updated_at = NOW()
		WHERE id = $1
	`, id, sealed)
	return err
}

func (d *DB) AddSeenUpdate(ctx context.Context, id, tag string) error {
	_, err := d.Pool.Exec(ctx, `
		UPDATE users SET seen_updates = array_append(seen_updates, $2), updated_at = NOW()
		WHERE id = $1 AND NOT ($2 = ANY(seen_updates))
	`, id, tag)
	return err
}

// GetWatchlist returns one page of a user's items, filtered and sorted per q,
// along with the total count across all pages.
func (d *DB) GetWatchlist(ctx context.Context, userID string, q models.WatchlistQuery) ([]models.WatchlistItem, int, error) {
	args := []any{userID, q.Types}
	where := "WHERE user_id = $1 AND media_type = ANY($2)"

	if q.Status != "" {
		args = append(args, q.Status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}

	// Total across every page, for the pagination metadata.
	var total int
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM watchlist_items %s`, where)
	if err := d.Pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count query: %w", err)
	}

	offset := (q.Page - 1) * q.PerPage
	args = append(args, q.PerPage, offset)

	dataQuery := fmt.Sprintf(`
		SELECT id, media_type, tmdb_id, mal_id, imdb_id, title, title_english, poster_path, backdrop_path, status,
		       progress_watched, progress_duration,
		       last_season_watched, last_episode_watched,
		       episodes_watched, episodes_total,
		       show_progress, plays, last_updated, format
		FROM watchlist_items
		%s
		ORDER BY %s %s
		LIMIT $%d OFFSET $%d
	`, where, q.Sort, q.Order, len(args)-1, len(args))

	rows, err := d.Pool.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("data query: %w", err)
	}
	defer rows.Close()

	var items []models.WatchlistItem
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	// [] rather than null in the JSON when there's nothing.
	if items == nil {
		items = []models.WatchlistItem{}
	}

	return items, total, nil
}

func (d *DB) GetItem(ctx context.Context, userID, itemID string, types []string) (*models.WatchlistItem, error) {
	row := d.Pool.QueryRow(ctx, `
		SELECT id, media_type, tmdb_id, mal_id, imdb_id, title, title_english, poster_path, backdrop_path, status,
		       progress_watched, progress_duration,
		       last_season_watched, last_episode_watched,
		       episodes_watched, episodes_total,
		       show_progress, plays, last_updated, format
		FROM watchlist_items
		WHERE user_id = $1 AND id = $2 AND media_type = ANY($3)
	`, userID, itemID, types)

	return scanItem(row)
}

// UpsertItem inserts or updates a watchlist item.
func (d *DB) UpsertItem(ctx context.Context, userID string, item *models.WatchlistItem, types []string) (bool, error) {
	showProgressJSON, err := json.Marshal(item.ShowProgress)
	if err != nil {
		return false, err
	}

	var inserted bool
	err = d.Pool.QueryRow(ctx, `
		INSERT INTO watchlist_items (
			id, user_id, media_type, tmdb_id, mal_id, imdb_id, title, title_english,
			poster_path, backdrop_path, status,
			progress_watched, progress_duration,
			last_season_watched, last_episode_watched,
			episodes_watched, episodes_total,
			show_progress, last_updated, format
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		ON CONFLICT (id, user_id) DO UPDATE SET
			media_type           = EXCLUDED.media_type,
			tmdb_id              = EXCLUDED.tmdb_id,
			mal_id               = EXCLUDED.mal_id,
			imdb_id              = EXCLUDED.imdb_id,
			title                = EXCLUDED.title,
			title_english        = EXCLUDED.title_english,
			poster_path          = EXCLUDED.poster_path,
			backdrop_path        = EXCLUDED.backdrop_path,
			status               = EXCLUDED.status,
			progress_watched     = EXCLUDED.progress_watched,
			progress_duration    = EXCLUDED.progress_duration,
			last_season_watched  = EXCLUDED.last_season_watched,
			last_episode_watched = EXCLUDED.last_episode_watched,
			episodes_watched     = EXCLUDED.episodes_watched,
			episodes_total       = EXCLUDED.episodes_total,
			show_progress        = EXCLUDED.show_progress,
			last_updated         = EXCLUDED.last_updated,
			format               = EXCLUDED.format
		WHERE watchlist_items.media_type = ANY($21)
		RETURNING (xmax = 0)
	`,
		item.ID, userID, item.Type, item.TmdbID, item.MalID, item.ImdbID, item.Title, item.TitleEnglish,
		item.PosterPath, item.BackdropPath, item.Status,
		item.Progress.Watched, item.Progress.Duration,
		item.LastSeasonWatched, item.LastEpisodeWatched,
		item.EpisodesWatched, item.EpisodesTotal,
		showProgressJSON, item.LastUpdated, item.Format, types,
	).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrOtherWatchlist
	}
	return inserted, err
}

func (d *DB) AddPlays(ctx context.Context, userID, itemID string, delta int) (int, error) {
	var plays int
	err := d.Pool.QueryRow(ctx, `
		UPDATE watchlist_items SET plays = GREATEST(plays + $3, 0)
		WHERE user_id = $1 AND id = $2
		RETURNING plays
	`, userID, itemID, delta).Scan(&plays)
	return plays, err
}

func (d *DB) DeleteItem(ctx context.Context, userID, itemID string, types []string) error {
	tag, err := d.Pool.Exec(ctx,
		`DELETE FROM watchlist_items WHERE user_id = $1 AND id = $2 AND media_type = ANY($3)`,
		userID, itemID, types,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("not found")
	}
	return nil
}

// rowScanner is the one method pgx.Row and pgx.Rows have in common,
// so scanItem works for both single-row and multi-row queries.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanItem(row rowScanner) (*models.WatchlistItem, error) {
	item := &models.WatchlistItem{}
	var showProgressJSON []byte

	var imdbID *string
	err := row.Scan(
		&item.ID, &item.Type, &item.TmdbID, &item.MalID, &imdbID, &item.Title, &item.TitleEnglish,
		&item.PosterPath, &item.BackdropPath, &item.Status,
		&item.Progress.Watched, &item.Progress.Duration,
		&item.LastSeasonWatched, &item.LastEpisodeWatched,
		&item.EpisodesWatched, &item.EpisodesTotal,
		&showProgressJSON, &item.Plays, &item.LastUpdated, &item.Format,
	)
	if err != nil {
		return nil, err
	}

	if imdbID != nil {
		item.ImdbID = *imdbID
	}

	if len(showProgressJSON) > 0 && string(showProgressJSON) != "null" {
		if err := json.Unmarshal(showProgressJSON, &item.ShowProgress); err != nil {
			return nil, err
		}
	}

	return item, nil
}

func (d *DB) BulkDeleteItems(ctx context.Context, userID string, ids, types []string) (int64, error) {
	tag, err := d.Pool.Exec(ctx,
		`DELETE FROM watchlist_items WHERE user_id = $1 and id = ANY($2) AND media_type = ANY($3)`,
		userID, ids, types,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

const notificationsLimit = 50

func (d *DB) NotifyReleased(ctx context.Context, entryID int64, n *models.Notification) error {
	if n.Type == "" {
		n.Type = "general"
	}
	if n.CreatedAt == 0 {
		n.CreatedAt = time.Now().UnixMilli()
	}
	_, err := d.Pool.Exec(ctx, `
		WITH claimed AS (DELETE FROM calendar_entries WHERE id = $1 RETURNING user_id)
		INSERT INTO notifications (user_id, type, title, body, poster_path, link, created_at)
		SELECT user_id, $2, $3, $4, $5, $6, $7 FROM claimed
	`, entryID, n.Type, n.Title, n.Body, n.PosterPath, n.Link, n.CreatedAt)
	return err
}

func (d *DB) GetNotifications(ctx context.Context, userID string) ([]models.Notification, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT id, type, title, body, poster_path, link, read, created_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, userID, notificationsLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []models.Notification{}
	for rows.Next() {
		var n models.Notification
		var poster, link *string
		if err := rows.Scan(&n.ID, &n.Type, &n.Title, &n.Body, &poster, &link, &n.Read, &n.CreatedAt); err != nil {
			return nil, err
		}
		if poster != nil {
			n.PosterPath = *poster
		}
		if link != nil {
			n.Link = *link
		}
		items = append(items, n)
	}
	return items, rows.Err()
}

func (d *DB) CountUnreadNotifications(ctx context.Context, userID string) (int, error) {
	var count int
	err := d.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND read = FALSE`,
		userID,
	).Scan(&count)
	return count, err
}

func (d *DB) MarkNotificationRead(ctx context.Context, userID string, id int64) error {
	tag, err := d.Pool.Exec(ctx,
		`UPDATE notifications SET read = TRUE WHERE user_id = $1 AND id = $2`,
		userID, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("not found")
	}
	return nil
}

func (d *DB) MarkAllNotificationsRead(ctx context.Context, userID string) error {
	_, err := d.Pool.Exec(ctx,
		`UPDATE notifications SET read = TRUE WHERE user_id = $1 AND read = FALSE`,
		userID,
	)
	return err
}

func (d *DB) GetWatchlistForSync(ctx context.Context, userID string) ([]models.WatchlistItem, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT id, media_type, imdb_id, title, poster_path, status
		FROM watchlist_items
		WHERE user_id = $1 AND status <> 'dropped'
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []models.WatchlistItem{}
	for rows.Next() {
		var item models.WatchlistItem
		var imdbID, poster *string
		if err := rows.Scan(&item.ID, &item.Type, &imdbID, &item.Title, &poster, &item.Status); err != nil {
			return nil, err
		}
		if imdbID != nil {
			item.ImdbID = *imdbID
		}
		if poster != nil {
			item.PosterPath = *poster
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (d *DB) UpsertCalendarEntry(ctx context.Context, e *models.CalendarEntry, release time.Time) error {
	_, err := d.Pool.Exec(ctx, `
		INSERT INTO calendar_entries (
			user_id, item_id, media_type, imdb_id, title, poster_path,
			season, episode, episode_title, release_date
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (user_id, item_id, season, episode) DO UPDATE SET
			media_type    = EXCLUDED.media_type,
			imdb_id       = EXCLUDED.imdb_id,
			title         = EXCLUDED.title,
			poster_path   = EXCLUDED.poster_path,
			episode_title = EXCLUDED.episode_title,
			release_date  = EXCLUDED.release_date
	`,
		e.UserID, e.ItemID, e.MediaType, nullString(e.ImdbID), e.Title, nullString(e.PosterPath),
		e.Season, e.Episode, nullString(e.EpisodeTitle), release,
	)
	return err
}

func (d *DB) DeleteStaleCalendarEntries(ctx context.Context, userID string) error {
	_, err := d.Pool.Exec(ctx, `
		DELETE FROM calendar_entries c
		WHERE c.user_id = $1
		  AND NOT EXISTS (
			SELECT 1 FROM watchlist_items w
			WHERE w.user_id = c.user_id
			  AND w.id = c.item_id
			  AND w.status <> 'dropped'
		  )
	`, userID)
	return err
}

func (d *DB) GetCalendar(ctx context.Context, userID string) ([]models.CalendarEntry, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT id, item_id, media_type, imdb_id, title, poster_path,
		       season, episode, episode_title,
		       EXTRACT(EPOCH FROM release_date)::BIGINT * 1000 AS release_ms,
		       (release_date <= NOW()) AS released
		FROM calendar_entries
		WHERE user_id = $1
		ORDER BY release_date ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanCalendarRows(rows)
}

func (d *DB) GetDueCalendarEntriesForUser(ctx context.Context, userID string) ([]models.CalendarEntry, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT id, user_id, item_id, media_type, imdb_id, title, poster_path,
		       season, episode, episode_title,
		       EXTRACT(EPOCH FROM release_date)::BIGINT * 1000 AS release_ms
		FROM calendar_entries
		WHERE user_id = $1 AND release_date <= NOW()
		ORDER BY release_date ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []models.CalendarEntry{}
	for rows.Next() {
		var e models.CalendarEntry
		var imdbID, poster, episodeTitle *string
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.ItemID, &e.MediaType, &imdbID, &e.Title, &poster,
			&e.Season, &e.Episode, &episodeTitle, &e.ReleaseDate,
		); err != nil {
			return nil, err
		}
		e.ImdbID = derefString(imdbID)
		e.PosterPath = derefString(poster)
		e.EpisodeTitle = derefString(episodeTitle)
		e.Released = true
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func scanCalendarRows(rows pgx.Rows) ([]models.CalendarEntry, error) {
	entries := []models.CalendarEntry{}
	for rows.Next() {
		var e models.CalendarEntry
		var imdbID, poster, episodeTitle *string
		if err := rows.Scan(
			&e.ID, &e.ItemID, &e.MediaType, &imdbID, &e.Title, &poster,
			&e.Season, &e.Episode, &episodeTitle, &e.ReleaseDate, &e.Released,
		); err != nil {
			return nil, err
		}
		e.ImdbID = derefString(imdbID)
		e.PosterPath = derefString(poster)
		e.EpisodeTitle = derefString(episodeTitle)
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
