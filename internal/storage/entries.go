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
	Date     workout.Date
	LoggedAt time.Time
	workout.Entry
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

	var exerciseID int64
	var name string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO exercises (key, name, created_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET key = excluded.key
		RETURNING id, name`,
		workout.ExerciseKey(e.Exercise), e.Exercise, now.Format(timestampLayout),
	).Scan(&exerciseID, &name)
	if err != nil {
		return Record{}, fmt.Errorf("add entry: save exercise: %w", err)
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO entries (exercise_id, performed_on, logged_at, weight_g) VALUES (?, ?, ?, ?)`,
		exerciseID, date.String(), now.Format(timestampLayout), int64(e.Weight),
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
	return Record{ID: id, Date: date, LoggedAt: now, Entry: e}, nil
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

func (s *Store) queryEntries(ctx context.Context, from, to workout.Date) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.id, e.performed_on, e.logged_at, e.weight_g, x.name
		FROM entries e
		JOIN exercises x ON x.id = e.exercise_id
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
		var (
			r               Record
			performedOn, ts string
			weight          int64
		)
		if err := rows.Scan(&r.ID, &performedOn, &ts, &weight, &r.Exercise); err != nil {
			return nil, err
		}
		if r.Date, err = workout.ParseDate(performedOn); err != nil {
			return nil, err
		}
		if r.LoggedAt, err = time.Parse(timestampLayout, ts); err != nil {
			return nil, err
		}
		r.Weight = workout.Weight(weight)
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
		var (
			id, seconds int64
			set         workout.Set
		)
		if err := rows.Scan(&id, &set.Reps, &seconds); err != nil {
			return err
		}
		set.Duration = time.Duration(seconds) * time.Second
		if r, ok := index[id]; ok {
			r.Sets = append(r.Sets, set)
		}
	}
	return rows.Err()
}
