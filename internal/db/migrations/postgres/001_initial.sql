-- +goose Up
-- PostgreSQL schema. Keep in sync with ../sqlite/001_initial.sql.

CREATE TABLE players (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE courses (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL,
    location   TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE tees (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id     BIGINT NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    gender        TEXT NOT NULL CHECK(gender IN ('M', 'F')),
    course_rating DOUBLE PRECISION NOT NULL,
    slope_rating  INTEGER NOT NULL,
    par           INTEGER NOT NULL
);

CREATE TABLE holes (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tee_id       BIGINT NOT NULL REFERENCES tees(id) ON DELETE CASCADE,
    number       INTEGER NOT NULL CHECK(number BETWEEN 1 AND 18),
    par          INTEGER NOT NULL CHECK(par BETWEEN 3 AND 5),
    stroke_index INTEGER NOT NULL CHECK(stroke_index BETWEEN 1 AND 18),
    UNIQUE(tee_id, number)
);

CREATE TABLE rounds (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id    BIGINT NOT NULL REFERENCES players(id),
    tee_id       BIGINT NOT NULL REFERENCES tees(id),
    date         DATE NOT NULL,
    type         TEXT NOT NULL CHECK(type IN ('hcp', 'training')),
    holes_played INTEGER NOT NULL CHECK(holes_played IN (9, 18)),
    score_diff   DOUBLE PRECISION,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE hole_scores (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    round_id       BIGINT NOT NULL REFERENCES rounds(id) ON DELETE CASCADE,
    hole_number    INTEGER NOT NULL CHECK(hole_number BETWEEN 1 AND 18),
    gross_score    INTEGER NOT NULL,
    adjusted_score INTEGER NOT NULL,
    UNIQUE(round_id, hole_number)
);

CREATE TABLE score_differentials (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    round_id       BIGINT NOT NULL REFERENCES rounds(id),
    player_id      BIGINT NOT NULL REFERENCES players(id),
    value          DOUBLE PRECISION NOT NULL,
    is_hcp_relevant BOOLEAN NOT NULL DEFAULT TRUE,
    calculated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE handicap_history (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id      BIGINT NOT NULL REFERENCES players(id),
    handicap_index DOUBLE PRECISION NOT NULL,
    low_hcp_index  DOUBLE PRECISION NOT NULL,
    calculated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_score_diff_player ON score_differentials(player_id, calculated_at);
CREATE INDEX idx_hcp_history_player ON handicap_history(player_id, calculated_at);
CREATE INDEX idx_rounds_player ON rounds(player_id, date);

-- +goose Down
DROP INDEX IF EXISTS idx_rounds_player;
DROP INDEX IF EXISTS idx_hcp_history_player;
DROP INDEX IF EXISTS idx_score_diff_player;
DROP TABLE handicap_history;
DROP TABLE score_differentials;
DROP TABLE hole_scores;
DROP TABLE rounds;
DROP TABLE holes;
DROP TABLE tees;
DROP TABLE courses;
DROP TABLE players;
