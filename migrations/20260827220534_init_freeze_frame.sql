-- +goose Up

ALTER TABLE films ADD COLUMN imdb_id TEXT CHECK (imdb_id ~ '^tt[0-9]+$');

CREATE TABLE games (
    id         INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    valid_at   DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    active     BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE UNIQUE INDEX games_active_day ON games(valid_at) WHERE active;

CREATE TABLE reels (
    id         INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    game_id    INTEGER NOT NULL REFERENCES games(id) ON DELETE RESTRICT,
    film_id    INTEGER NOT NULL REFERENCES films(id) ON DELETE RESTRICT,
    seq        SMALLINT NOT NULL CHECK (seq BETWEEN 1 AND 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (game_id, seq),
    UNIQUE (game_id, film_id)
);

CREATE INDEX idx_reels_film_id ON reels(film_id);

CREATE TABLE reel_alternatives (
    id         INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    reel_id    INTEGER NOT NULL REFERENCES reels(id) ON DELETE RESTRICT,
    film_id    INTEGER NOT NULL REFERENCES films(id) ON DELETE RESTRICT,
    seq        SMALLINT NOT NULL CHECK (seq BETWEEN 1 AND 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (reel_id, seq),
    UNIQUE (reel_id, film_id)
);

CREATE INDEX idx_reel_alternatives_film_id ON reel_alternatives(film_id);

CREATE TABLE frames (
    id            INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    film_id       INTEGER NOT NULL REFERENCES films(id) ON DELETE RESTRICT,
    image_path    TEXT NOT NULL UNIQUE,
    curated_order SMALLINT CHECK (curated_order BETWEEN 1 AND 4),
    approved      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_frames_film_id ON frames(film_id);

CREATE TABLE reel_frames (
    id         INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    reel_id    INTEGER NOT NULL REFERENCES reels(id) ON DELETE RESTRICT,
    frame_id   INTEGER NOT NULL REFERENCES frames(id) ON DELETE RESTRICT,
    difficulty SMALLINT NOT NULL CHECK (difficulty BETWEEN 1 AND 10), -- feeds the multiplier, not the reveal order
    seq        SMALLINT NOT NULL CHECK (seq BETWEEN 1 AND 5),
    UNIQUE (reel_id, frame_id),
    UNIQUE (reel_id, seq)
);

CREATE INDEX idx_reel_frames_frame_id ON reel_frames(frame_id);

CREATE TABLE freeze_frame_plays (
    id          UUID PRIMARY KEY DEFAULT uuidv7(),
    game_id     INTEGER NOT NULL REFERENCES games(id),
    player_key  TEXT NOT NULL,
    user_id     UUID REFERENCES users(id),
    progress    JSONB NOT NULL DEFAULT '{}',
    score       INTEGER NOT NULL DEFAULT 0 CHECK (score BETWEEN 0 AND 1000),
    finished    BOOLEAN NOT NULL DEFAULT FALSE,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    UNIQUE (game_id, player_key)
);

CREATE UNIQUE INDEX freeze_frame_account_day ON freeze_frame_plays(game_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX freeze_frame_history ON freeze_frame_plays(user_id, game_id) WHERE finished;

-- +goose Down

DROP TABLE freeze_frame_plays;
DROP TABLE reel_frames;
DROP TABLE frames;
DROP TABLE reel_alternatives;
DROP TABLE reels;
DROP TABLE games;
ALTER TABLE films DROP COLUMN imdb_id;
