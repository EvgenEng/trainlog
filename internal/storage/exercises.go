package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Exercise describes an exercise and how often it was done.
type Exercise struct {
	Name    string
	Entries int
	Days    int
	First   workout.Date
	Last    workout.Date
}

// Exercises lists exercises that have entries, most recently done first.
func (s *Store) Exercises(ctx context.Context) ([]Exercise, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT x.name, count(*), count(DISTINCT e.performed_on), min(e.performed_on), max(e.performed_on)
		FROM exercises x
		JOIN entries e ON e.exercise_id = x.id
		GROUP BY x.id
		ORDER BY max(e.performed_on) DESC, count(DISTINCT e.performed_on) DESC, x.key`)
	if err != nil {
		return nil, fmt.Errorf("list exercises: %w", err)
	}
	defer rows.Close()

	var list []Exercise
	for rows.Next() {
		var (
			x           Exercise
			first, last string
		)
		if err := rows.Scan(&x.Name, &x.Entries, &x.Days, &first, &last); err != nil {
			return nil, fmt.Errorf("list exercises: %w", err)
		}
		if x.First, err = workout.ParseDate(first); err != nil {
			return nil, fmt.Errorf("list exercises: %w", err)
		}
		if x.Last, err = workout.ParseDate(last); err != nil {
			return nil, fmt.Errorf("list exercises: %w", err)
		}
		list = append(list, x)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list exercises: %w", err)
	}
	return list, nil
}

// ExerciseNames returns the canonical names of all known exercises.
func (s *Store) ExerciseNames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM exercises ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("list exercise names: %w", err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("list exercise names: %w", err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list exercise names: %w", err)
	}
	return names, nil
}

// Rename is the outcome of RenameExercise.
type Rename struct {
	From, To string
	// Merged is set when the new name belonged to another exercise and the
	// entries were moved to it. Moved counts those entries.
	Merged bool
	Moved  int64
}

// RenameExercise gives an exercise a new name. If another exercise already
// has that name, the two are merged: entries move to the existing one and
// the old exercise is removed. It returns ErrNotFound if from does not exist.
func (s *Store) RenameExercise(ctx context.Context, from, to string) (Rename, error) {
	to, err := workout.CleanName(to)
	if err != nil {
		return Rename{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Rename{}, fmt.Errorf("rename exercise: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	srcID, srcName, err := exerciseByKey(ctx, tx, workout.ExerciseKey(from))
	if err != nil {
		return Rename{}, err
	}
	dstID, dstName, err := exerciseByKey(ctx, tx, workout.ExerciseKey(to))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Rename{}, err
	}

	result := Rename{From: srcName, To: to}
	if errors.Is(err, ErrNotFound) || dstID == srcID {
		_, err = tx.ExecContext(ctx, `UPDATE exercises SET key = ?, name = ? WHERE id = ?`,
			workout.ExerciseKey(to), to, srcID)
		if err != nil {
			return Rename{}, fmt.Errorf("rename exercise: %w", err)
		}
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE entries SET exercise_id = ? WHERE exercise_id = ?`, dstID, srcID)
		if err != nil {
			return Rename{}, fmt.Errorf("merge exercises: %w", err)
		}
		if result.Moved, err = res.RowsAffected(); err != nil {
			return Rename{}, fmt.Errorf("merge exercises: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM exercises WHERE id = ?`, srcID); err != nil {
			return Rename{}, fmt.Errorf("merge exercises: %w", err)
		}
		result.To, result.Merged = dstName, true
	}

	if err := tx.Commit(); err != nil {
		return Rename{}, fmt.Errorf("rename exercise: %w", err)
	}
	return result, nil
}

func exerciseByKey(ctx context.Context, tx *sql.Tx, key string) (id int64, name string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id, name FROM exercises WHERE key = ?`, key).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", fmt.Errorf("find exercise: %w", err)
	}
	return id, name, nil
}
