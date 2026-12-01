-- One copy of each Deezer track's details, shared by playlists and likes so they
-- render without calling Deezer again. Upserted whenever a track is saved anywhere.
CREATE TABLE IF NOT EXISTS music_tracks (
    id               TEXT        PRIMARY KEY,
    title            TEXT        NOT NULL,
    artist           TEXT        NOT NULL,
    album            TEXT        NOT NULL DEFAULT '',
    cover_url        TEXT        NOT NULL DEFAULT '',
    duration_seconds INTEGER     NOT NULL DEFAULT 0,
    explicit         BOOLEAN     NOT NULL DEFAULT FALSE,
    preview_url      TEXT,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS music_playlists (
    id          BIGSERIAL   PRIMARY KEY,
    user_id     TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    cover_url   TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS music_playlists_user_idx
    ON music_playlists (user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS music_playlist_tracks (
    playlist_id BIGINT      NOT NULL REFERENCES music_playlists(id) ON DELETE CASCADE,
    track_id    TEXT        NOT NULL REFERENCES music_tracks(id),
    position    INTEGER     NOT NULL,
    added_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (playlist_id, track_id)
);

CREATE INDEX IF NOT EXISTS music_playlist_tracks_order_idx
    ON music_playlist_tracks (playlist_id, position);

CREATE TABLE IF NOT EXISTS music_likes (
    user_id    TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    track_id   TEXT        NOT NULL REFERENCES music_tracks(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, track_id)
);

CREATE INDEX IF NOT EXISTS music_likes_user_time_idx
    ON music_likes (user_id, created_at DESC);

-- Deezer albums, artists and playlists the user saved to their library.
CREATE TABLE IF NOT EXISTS music_library (
    user_id    TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL CHECK (kind IN ('album', 'artist', 'playlist')),
    deezer_id  TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    subtitle   TEXT        NOT NULL DEFAULT '',
    cover_url  TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, kind, deezer_id)
);

CREATE INDEX IF NOT EXISTS music_library_user_time_idx
    ON music_library (user_id, created_at DESC);
