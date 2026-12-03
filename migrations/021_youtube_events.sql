CREATE TABLE IF NOT EXISTS youtube_events (
    id               BIGSERIAL   PRIMARY KEY,
    user_id          TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind             TEXT        NOT NULL,
    video_id         TEXT        NOT NULL DEFAULT '',
    channel_id       TEXT        NOT NULL DEFAULT '',
    topic            TEXT        NOT NULL DEFAULT '',
    progress         REAL        NOT NULL DEFAULT 0,
    position_seconds INTEGER     NOT NULL DEFAULT 0,
    details          JSONB       NOT NULL DEFAULT '{}'::jsonb,
    source           TEXT        NOT NULL DEFAULT 'awatch',
    device           TEXT        NOT NULL DEFAULT '',
    happened_at      TIMESTAMPTZ NOT NULL,
    client_id        TEXT        NOT NULL,
    UNIQUE (user_id, client_id)
);

CREATE INDEX IF NOT EXISTS youtube_events_user_idx ON youtube_events (user_id, id);
CREATE INDEX IF NOT EXISTS youtube_events_user_kind_idx ON youtube_events (user_id, kind, happened_at DESC);
