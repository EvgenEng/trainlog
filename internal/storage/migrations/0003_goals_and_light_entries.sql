-- A light entry is a recovery workout: it keeps the streak but is not load.
ALTER TABLE entries ADD COLUMN light INTEGER NOT NULL DEFAULT 0 CHECK (light IN (0, 1));

-- At most one weekly goal per exercise. The goal for the number of training
-- days a week is stored with an empty key.
CREATE TABLE goals (
    key    TEXT    PRIMARY KEY,
    name   TEXT    NOT NULL,
    kind   TEXT    NOT NULL CHECK (kind IN ('reps', 'volume', 'time', 'days')),
    target INTEGER NOT NULL CHECK (target > 0),
    CHECK ((kind = 'days') = (key = ''))
) WITHOUT ROWID;
