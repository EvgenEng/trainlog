CREATE TABLE exercises (
    id         INTEGER PRIMARY KEY,
    key        TEXT    NOT NULL UNIQUE,
    name       TEXT    NOT NULL,
    created_at TEXT    NOT NULL
);

CREATE TABLE entries (
    id           INTEGER PRIMARY KEY,
    exercise_id  INTEGER NOT NULL REFERENCES exercises (id),
    performed_on TEXT    NOT NULL,
    logged_at    TEXT    NOT NULL,
    weight_g     INTEGER NOT NULL CHECK (weight_g >= 0)
);

CREATE INDEX entries_performed_on ON entries (performed_on);
CREATE INDEX entries_exercise_id ON entries (exercise_id);

CREATE TABLE sets (
    entry_id   INTEGER NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    reps       INTEGER NOT NULL CHECK (reps >= 0),
    duration_s INTEGER NOT NULL CHECK (duration_s >= 0),
    CHECK ((reps > 0) <> (duration_s > 0)),
    PRIMARY KEY (entry_id, position)
) WITHOUT ROWID;
