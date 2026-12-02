package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/ayMissouri/watchlist-go.git/internal/models"
)

var (
	ErrMusicNotFound = errors.New("not found")
	// ErrMusicReorder means the ids sent were not exactly the playlist's tracks.
	ErrMusicReorder = errors.New("track_ids must list every track in the playlist exactly once")
)

const musicTrackCols = `t.id, t.title, t.title_short, t.artist, t.album, t.cover_url, t.duration_seconds, t.explicit, t.preview_url, t.track_position`

const musicPlaylistSelect = `
	SELECT p.id, p.name, p.description,
	       COALESCE(p.cover_url, (
	           SELECT t.cover_url FROM music_playlist_tracks pt
	           JOIN music_tracks t ON t.id = pt.track_id
	           WHERE pt.playlist_id = p.id
	           ORDER BY pt.position LIMIT 1
	       ), ''),
	       (SELECT COUNT(*) FROM music_playlist_tracks pt WHERE pt.playlist_id = p.id),
	       (EXTRACT(EPOCH FROM p.created_at) * 1000)::BIGINT,
	       (EXTRACT(EPOCH FROM p.updated_at) * 1000)::BIGINT
	FROM music_playlists p`

func scanMusicPlaylist(row rowScanner) (models.MusicPlaylist, error) {
	var p models.MusicPlaylist
	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.CoverURL, &p.TrackCount, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

func scanMusicTrack(row rowScanner, extra ...any) (models.MusicTrack, error) {
	var t models.MusicTrack
	dest := append([]any{&t.ID, &t.Title, &t.TitleShort, &t.Artist, &t.Album, &t.CoverURL, &t.DurationSeconds, &t.Explicit, &t.PreviewURL, &t.TrackPosition}, extra...)
	err := row.Scan(dest...)
	return t, err
}

// upsertMusicTracks saves the tracks' details. The caller must pass tracks with unique ids.
func upsertMusicTracks(ctx context.Context, tx pgx.Tx, tracks []models.MusicTrack) error {
	if len(tracks) == 0 {
		return nil
	}
	n := len(tracks)
	ids, titles, titleShorts, artists, albums, covers := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	durations, explicit, previews, positions := make([]int32, n), make([]bool, n), make([]*string, n), make([]int32, n)
	for i, t := range tracks {
		ids[i], titles[i], titleShorts[i], artists[i], albums[i], covers[i] = t.ID, t.Title, t.TitleShort, t.Artist, t.Album, t.CoverURL
		durations[i], explicit[i], previews[i], positions[i] = int32(t.DurationSeconds), t.Explicit, t.PreviewURL, int32(t.TrackPosition)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO music_tracks (id, title, title_short, artist, album, cover_url, duration_seconds, explicit, preview_url, track_position)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::int[], $8::bool[], $9::text[], $10::int[])
		ON CONFLICT (id) DO UPDATE SET
		    title            = EXCLUDED.title,
		    title_short      = EXCLUDED.title_short,
		    artist           = EXCLUDED.artist,
		    album            = EXCLUDED.album,
		    cover_url        = EXCLUDED.cover_url,
		    duration_seconds = EXCLUDED.duration_seconds,
		    explicit         = EXCLUDED.explicit,
		    preview_url      = EXCLUDED.preview_url,
		    track_position   = EXCLUDED.track_position,
		    updated_at       = NOW()
	`, ids, titles, titleShorts, artists, albums, covers, durations, explicit, previews, positions)
	return err
}

// lockMusicPlaylist checks the playlist is the user's and holds it until the
// transaction ends, so concurrent adds don't hand out the same positions.
func lockMusicPlaylist(ctx context.Context, tx pgx.Tx, userID string, id int64) error {
	var one int
	err := tx.QueryRow(ctx,
		`SELECT 1 FROM music_playlists WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID,
	).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMusicNotFound
	}
	return err
}

// appendMusicPlaylistTracks adds tracks after the last one; tracks already there stay put.
func appendMusicPlaylistTracks(ctx context.Context, tx pgx.Tx, id int64, tracks []models.MusicTrack) error {
	if len(tracks) == 0 {
		return nil
	}
	if err := upsertMusicTracks(ctx, tx, tracks); err != nil {
		return err
	}
	ids := make([]string, len(tracks))
	for i, t := range tracks {
		ids[i] = t.ID
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO music_playlist_tracks (playlist_id, track_id, position)
		SELECT $1, t.id, base.p + t.ord
		FROM unnest($2::text[]) WITH ORDINALITY AS t(id, ord),
		     (SELECT COALESCE(MAX(position), 0) AS p FROM music_playlist_tracks WHERE playlist_id = $1) AS base
		ON CONFLICT DO NOTHING
	`, id, ids)
	return err
}

func (d *DB) ListMusicPlaylists(ctx context.Context, userID string) ([]models.MusicPlaylist, error) {
	rows, err := d.Pool.Query(ctx, musicPlaylistSelect+` WHERE p.user_id = $1 ORDER BY p.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MusicPlaylist{}
	for rows.Next() {
		p, err := scanMusicPlaylist(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetMusicPlaylist returns the playlist with its tracks in order.
func (d *DB) GetMusicPlaylist(ctx context.Context, userID string, id int64) (*models.MusicPlaylist, error) {
	p, err := scanMusicPlaylist(d.Pool.QueryRow(ctx, musicPlaylistSelect+` WHERE p.id = $1 AND p.user_id = $2`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMusicNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := d.Pool.Query(ctx, `
		SELECT `+musicTrackCols+`
		FROM music_playlist_tracks pt JOIN music_tracks t ON t.id = pt.track_id
		WHERE pt.playlist_id = $1
		ORDER BY pt.position
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p.Tracks = []models.MusicTrack{}
	for rows.Next() {
		t, err := scanMusicTrack(rows)
		if err != nil {
			return nil, err
		}
		p.Tracks = append(p.Tracks, t)
	}
	return &p, rows.Err()
}

func (d *DB) CreateMusicPlaylist(ctx context.Context, userID, name, description string, tracks []models.MusicTrack) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO music_playlists (user_id, name, description) VALUES ($1, $2, $3) RETURNING id
		`, userID, name, description).Scan(&id); err != nil {
			return err
		}
		return appendMusicPlaylistTracks(ctx, tx, id, tracks)
	})
	return id, err
}

func (d *DB) UpdateMusicPlaylist(ctx context.Context, userID string, id int64, req models.UpdateMusicPlaylistRequest) error {
	tag, err := d.Pool.Exec(ctx, `
		UPDATE music_playlists SET
		    name        = COALESCE($3, name),
		    description = COALESCE($4, description),
		    cover_url   = CASE WHEN $5::text IS NULL THEN cover_url ELSE NULLIF($5, '') END,
		    updated_at  = NOW()
		WHERE id = $1 AND user_id = $2
	`, id, userID, req.Name, req.Description, req.CoverURL)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMusicNotFound
	}
	return nil
}

func (d *DB) DeleteMusicPlaylist(ctx context.Context, userID string, id int64) error {
	tag, err := d.Pool.Exec(ctx, `DELETE FROM music_playlists WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMusicNotFound
	}
	return nil
}

func (d *DB) AddMusicPlaylistTracks(ctx context.Context, userID string, id int64, tracks []models.MusicTrack) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := lockMusicPlaylist(ctx, tx, userID, id); err != nil {
			return err
		}
		if err := appendMusicPlaylistTracks(ctx, tx, id, tracks); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE music_playlists SET updated_at = NOW() WHERE id = $1`, id)
		return err
	})
}

// RemoveMusicPlaylistTrack returns ErrMusicNotFound when the playlist isn't the user's
// or the track isn't in it.
func (d *DB) RemoveMusicPlaylistTrack(ctx context.Context, userID string, id int64, trackID string) error {
	tag, err := d.Pool.Exec(ctx, `
		WITH gone AS (
		    DELETE FROM music_playlist_tracks pt
		    USING music_playlists p
		    WHERE pt.playlist_id = p.id AND p.id = $1 AND p.user_id = $2 AND pt.track_id = $3
		    RETURNING 1
		)
		UPDATE music_playlists SET updated_at = NOW()
		WHERE id = $1 AND EXISTS (SELECT 1 FROM gone)
	`, id, userID, trackID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMusicNotFound
	}
	return nil
}

// ReorderMusicPlaylist sets the order to trackIDs, which must be every track in the
// playlist exactly once.
func (d *DB) ReorderMusicPlaylist(ctx context.Context, userID string, id int64, trackIDs []string) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := lockMusicPlaylist(ctx, tx, userID, id); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM music_playlist_tracks WHERE playlist_id = $1`, id,
		).Scan(&count); err != nil {
			return err
		}
		if count != len(trackIDs) {
			return ErrMusicReorder
		}
		// A repeated id updates its row once, so it shows up as a short count too.
		tag, err := tx.Exec(ctx, `
			UPDATE music_playlist_tracks pt SET position = o.ord
			FROM unnest($2::text[]) WITH ORDINALITY AS o(track_id, ord)
			WHERE pt.playlist_id = $1 AND pt.track_id = o.track_id
		`, id, trackIDs)
		if err != nil {
			return err
		}
		if int(tag.RowsAffected()) != count {
			return ErrMusicReorder // rolls the partial update back
		}
		_, err = tx.Exec(ctx, `UPDATE music_playlists SET updated_at = NOW() WHERE id = $1`, id)
		return err
	})
}

func (d *DB) ListMusicLikes(ctx context.Context, userID string) ([]models.LikedMusicTrack, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT `+musicTrackCols+`, (EXTRACT(EPOCH FROM l.created_at) * 1000)::BIGINT
		FROM music_likes l JOIN music_tracks t ON t.id = l.track_id
		WHERE l.user_id = $1
		ORDER BY l.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.LikedMusicTrack{}
	for rows.Next() {
		var liked int64
		t, err := scanMusicTrack(rows, &liked)
		if err != nil {
			return nil, err
		}
		out = append(out, models.LikedMusicTrack{MusicTrack: t, LikedAt: liked})
	}
	return out, rows.Err()
}

func (d *DB) LikeMusicTrack(ctx context.Context, userID string, track models.MusicTrack) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := upsertMusicTracks(ctx, tx, []models.MusicTrack{track}); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO music_likes (user_id, track_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			userID, track.ID)
		return err
	})
}

func (d *DB) UnlikeMusicTrack(ctx context.Context, userID, trackID string) error {
	_, err := d.Pool.Exec(ctx, `DELETE FROM music_likes WHERE user_id = $1 AND track_id = $2`, userID, trackID)
	return err
}

// ListMusicLibrary returns saved items, newest first; an empty kind returns every kind.
func (d *DB) ListMusicLibrary(ctx context.Context, userID, kind string) ([]models.MusicLibraryItem, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT kind, deezer_id, title, subtitle, cover_url, (EXTRACT(EPOCH FROM created_at) * 1000)::BIGINT
		FROM music_library
		WHERE user_id = $1 AND ($2 = '' OR kind = $2)
		ORDER BY created_at DESC
	`, userID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MusicLibraryItem{}
	for rows.Next() {
		var it models.MusicLibraryItem
		if err := rows.Scan(&it.Kind, &it.ID, &it.Title, &it.Subtitle, &it.CoverURL, &it.SavedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// SaveMusicLibraryItem saves the item, or refreshes its details if already saved.
func (d *DB) SaveMusicLibraryItem(ctx context.Context, userID string, it models.MusicLibraryItem) error {
	_, err := d.Pool.Exec(ctx, `
		INSERT INTO music_library (user_id, kind, deezer_id, title, subtitle, cover_url)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, kind, deezer_id) DO UPDATE SET
		    title = EXCLUDED.title, subtitle = EXCLUDED.subtitle, cover_url = EXCLUDED.cover_url
	`, userID, it.Kind, it.ID, it.Title, it.Subtitle, it.CoverURL)
	return err
}

func (d *DB) DeleteMusicLibraryItem(ctx context.Context, userID, kind, id string) error {
	_, err := d.Pool.Exec(ctx,
		`DELETE FROM music_library WHERE user_id = $1 AND kind = $2 AND deezer_id = $3`, userID, kind, id)
	return err
}
