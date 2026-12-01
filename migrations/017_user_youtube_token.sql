ALTER TABLE users
    ADD COLUMN IF NOT EXISTS youtube_token BYTEA;

UPDATE users SET settings = settings - 'youtube' WHERE settings ? 'youtube';
