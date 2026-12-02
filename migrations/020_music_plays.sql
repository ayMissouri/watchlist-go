CREATE TABLE IF NOT EXISTS music_plays (
    id          BIGSERIAL   PRIMARY KEY,
    user_id     TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    track_id    TEXT        NOT NULL REFERENCES music_tracks(id),
    -- Each artist on the song, so "Cardi B, Bad Bunny & J Balvin" counts for all three.
    artists     TEXT[]      NOT NULL,
    played_at   TIMESTAMPTZ NOT NULL,
    listened_ms INTEGER     NOT NULL CHECK (listened_ms >= 0),
    -- Played to its end, rather than skipped or stopped.
    completed   BOOLEAN     NOT NULL DEFAULT FALSE,
    -- Half the song or four minutes. Skips are kept but not counted.
    counted     BOOLEAN     NOT NULL,
    -- The page it was played from: album, artist, playlist, mine, liked, genre or radio.
    source_kind TEXT        NOT NULL DEFAULT '',
    source_id   TEXT        NOT NULL DEFAULT '',
    device      TEXT        NOT NULL DEFAULT '',
    client_id   TEXT        NOT NULL,
    UNIQUE (user_id, client_id)
);

CREATE INDEX IF NOT EXISTS music_plays_user_time_idx
    ON music_plays (user_id, played_at DESC);
