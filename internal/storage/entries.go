package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Record is a stored entry together with its bookkeeping data.
type Record struct {
	ID       int64
	LoggedAt time.Time
	workout.Dated
}

const timestampLayout = time.RFC3339

// Add stores e under the given day. The first spelling of an exercise name
// becomes its canonical one: after "Махи" was recorded, "махи" is stored and
// returned as "Махи".
func (s *Store) Add(ctx context.Context, date workout.Date, e workout.Entry) (Record, error) {
	if len(e.Sets) == 0 {
		return Record{}, errors.New("add entry: no sets")
	}
	now := s.now().UTC().Truncate(time.Second)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("add entry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	exerciseID, name, err := upsertExercise(ctx, tx, e.Exercise, now)
	if err != nil {
		return Record{}, fmt.Errorf("add entry: %w", err)
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO entries (exercise_id, performed_on, logged_at, weight_g, note, light) VALUES (?, ?, ?, ?, ?, ?)`,
		exerciseID, date.String(), now.Format(timestampLayout), int64(e.Weight), e.Note, e.Light,
	)
	if err != nil {
		return Record{}, fmt.Errorf("add entry: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Record{}, fmt.Errorf("add entry: %w", err)
	}

	if err := insertSets(ctx, tx, id, e.Sets); err != nil {
		return Record{}, fmt.Errorf("add entry: save sets: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Record{}, fmt.Errorf("add entry: %w", err)
	}

	e.Exercise = name
	return Record{ID: id, LoggedAt: now, Dated: workout.Dated{Date: date, Entry: e}}, nil
}

// upsertExercise returns the exercise with the same key as name, creating
// it if needed, together with its canonical spelling.
func upsertExercise(ctx context.Context, tx *sql.Tx, name string, now time.Time) (id int64, canonical string, err error) {
	err = tx.QueryRowContext(ctx, `
		INSERT INTO exercises (key, name, created_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET key = excluded.key
		RETURNING id, name`,
		workout.ExerciseKey(name), name, now.Format(timestampLayout),
	).Scan(&id, &canonical)
	if err != nil {
		return 0, "", fmt.Errorf("save exercise: %w", err)
	}
	return id, canonical, nil
}

func insertSets(ctx context.Context, tx *sql.Tx, entryID int64, sets []workout.Set) error {
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO sets (entry_id, position, reps, duration_s) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for i, set := range sets {
		if _, err := stmt.ExecContext(ctx, entryID, i, set.Reps, int64(set.Duration/time.Second)); err != nil {
			return err
		}
	}
	return nil
}

// Entries returns the entries recorded between from and to inclusive,
// in the order they were added.
func (s *Store) Entries(ctx context.Context, from, to workout.Date) ([]Record, error) {
	records, err := s.queryEntries(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	if err := s.loadSets(ctx, records, from, to); err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	return records, nil
}

// selectRecord lists the columns that scanRecord expects, in order.
const selectRecord = `
	SELECT e.id, e.exercise_id, e.performed_on, e.logged_at, e.weight_g, e.note, e.light, x.name
	FROM entries e
	JOIN exercises x ON x.id = e.exercise_id`

// scanRecord reads a row produced by selectRecord. Sets are loaded separately.
func scanRecord(row interface{ Scan(...any) error }) (r Record, exerciseID int64, err error) {
	var (
		performedOn, ts string
		weight          int64
	)
	if err := row.Scan(&r.ID, &exerciseID, &performedOn, &ts, &weight, &r.Note, &r.Light, &r.Exercise); err != nil {
		return Record{}, 0, err
	}
	if r.Date, err = workout.ParseDate(performedOn); err != nil {
		return Record{}, 0, err
	}
	if r.LoggedAt, err = time.Parse(timestampLayout, ts); err != nil {
		return Record{}, 0, err
	}
	r.Weight = workout.Weight(weight)
	return r, exerciseID, nil
}

func (s *Store) queryEntries(ctx context.Context, from, to workout.Date) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, selectRecord+`
		WHERE e.performed_on BETWEEN ? AND ?
		ORDER BY e.performed_on, e.id`,
		from.String(), to.String(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []Record
	for rows.Next() {
		r, _, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

// loadSets fills in the sets of records, which must be exactly the entries
// between from and to. One query serves all records, and filtering by date
// rather than by a list of IDs keeps it within SQLite's parameter limit.
func (s *Store) loadSets(ctx context.Context, records []Record, from, to workout.Date) error {
	if len(records) == 0 {
		return nil
	}

	index := make(map[int64]*Record, len(records))
	for i := range records {
		index[records[i].ID] = &records[i]
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT s.entry_id, s.reps, s.duration_s
		FROM sets s
		JOIN entries e ON e.id = s.entry_id
		WHERE e.performed_on BETWEEN ? AND ?
		ORDER BY s.entry_id, s.position`,
		from.String(), to.String(),
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		id, set, err := scanSet(rows)
		if err != nil {
			return err
		}
		if r, ok := index[id]; ok {
			r.Sets = append(r.Sets, set)
		}
	}
	return rows.Err()
}

// scanSet reads a row of (entry_id, reps, duration_s).
func scanSet(rows *sql.Rows) (entryID int64, set workout.Set, err error) {
	var seconds int64
	if err := rows.Scan(&entryID, &set.Reps, &seconds); err != nil {
		return 0, workout.Set{}, err
	}
	set.Duration = time.Duration(seconds) * time.Second
	return entryID, set, nil
}

func entrySets(ctx context.Context, tx *sql.Tx, entryID int64) ([]workout.Set, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT entry_id, reps, duration_s FROM sets WHERE entry_id = ? ORDER BY position`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sets []workout.Set
	for rows.Next() {
		_, set, err := scanSet(rows)
		if err != nil {
			return nil, err
		}
		sets = append(sets, set)
	}
	return sets, rows.Err()
}

// AllEntries returns every entry in the diary, oldest first.
func (s *Store) AllEntries(ctx context.Context) ([]Record, error) {
	return s.Entries(ctx, workout.Date{Year: 1, Month: 1, Day: 1}, workout.Date{Year: 9999, Month: 12, Day: 31})
}

// Days returns every day that has at least one entry, oldest first.
func (s *Store) Days(ctx context.Context) ([]workout.Date, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT performed_on FROM entries ORDER BY performed_on`)
	if err != nil {
		return nil, fmt.Errorf("list days: %w", err)
	}
	defer rows.Close()

	var days []workout.Date
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, fmt.Errorf("list days: %w", err)
		}
		d, err := workout.ParseDate(text)
		if err != nil {
			return nil, fmt.Errorf("list days: %w", err)
		}
		days = append(days, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list days: %w", err)
	}
	return days, nil
}
