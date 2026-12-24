package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Get returns the entry with the given ID, or ErrNotFound.
func (s *Store) Get(ctx context.Context, id int64) (Record, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("get entry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	r, _, err := loadRecord(ctx, tx, ` WHERE e.id = ?`, id)
	return r, err
}

// Delete removes the entry with the given ID and returns it.
// It returns ErrNotFound if there is no such entry.
func (s *Store) Delete(ctx context.Context, id int64) (Record, error) {
	return s.deleteOne(ctx, ` WHERE e.id = ?`, id)
}

// DeleteLast removes the most recently added entry and returns it.
// It returns ErrNotFound when there are no entries.
func (s *Store) DeleteLast(ctx context.Context) (Record, error) {
	return s.deleteOne(ctx, ` ORDER BY e.id DESC LIMIT 1`)
}

// deleteOne removes the entry selected by tail. An exercise left without
// entries is removed too, so a typo deleted right away does not linger in
// the list of exercises.
func (s *Store) deleteOne(ctx context.Context, tail string, args ...any) (Record, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("delete entry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	r, exerciseID, err := loadRecord(ctx, tx, tail, args...)
	if err != nil {
		return Record{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE id = ?`, r.ID); err != nil {
		return Record{}, fmt.Errorf("delete entry: %w", err)
	}
	if err := removeUnusedExercise(ctx, tx, exerciseID); err != nil {
		return Record{}, err
	}
	if err := tx.Commit(); err != nil {
		return Record{}, fmt.Errorf("delete entry: %w", err)
	}
	return r, nil
}

// Update replaces the content and the day of an entry and returns the entry
// as it was before and as it is now. The time it was logged stays the same.
// It returns ErrNotFound if there is no such entry.
func (s *Store) Update(ctx context.Context, id int64, date workout.Date, e workout.Entry) (before, after Record, err error) {
	if len(e.Sets) == 0 {
		return Record{}, Record{}, errors.New("update entry: no sets")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, Record{}, fmt.Errorf("update entry: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	before, oldExercise, err := loadRecord(ctx, tx, ` WHERE e.id = ?`, id)
	if err != nil {
		return Record{}, Record{}, err
	}

	newExercise, name, err := upsertExercise(ctx, tx, e.Exercise, s.now().UTC())
	if err != nil {
		return Record{}, Record{}, fmt.Errorf("update entry: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE entries SET exercise_id = ?, performed_on = ?, weight_g = ?, note = ?, light = ? WHERE id = ?`,
		newExercise, date.String(), int64(e.Weight), e.Note, e.Light, id,
	)
	if err != nil {
		return Record{}, Record{}, fmt.Errorf("update entry: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sets WHERE entry_id = ?`, id); err != nil {
		return Record{}, Record{}, fmt.Errorf("update entry: %w", err)
	}
	if err := insertSets(ctx, tx, id, e.Sets); err != nil {
		return Record{}, Record{}, fmt.Errorf("update entry: save sets: %w", err)
	}
	if oldExercise != newExercise {
		if err := removeUnusedExercise(ctx, tx, oldExercise); err != nil {
			return Record{}, Record{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Record{}, Record{}, fmt.Errorf("update entry: %w", err)
	}

	e.Exercise = name
	after = Record{ID: id, LoggedAt: before.LoggedAt, Dated: workout.Dated{Date: date, Entry: e}}
	return before, after, nil
}

// loadRecord reads the entry selected by tail, with its sets, and the ID of
// its exercise. tail must select at most one row.
func loadRecord(ctx context.Context, tx *sql.Tx, tail string, args ...any) (Record, int64, error) {
	r, exerciseID, err := scanRecord(tx.QueryRowContext(ctx, selectRecord+tail, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, 0, ErrNotFound
	}
	if err != nil {
		return Record{}, 0, fmt.Errorf("load entry: %w", err)
	}
	if r.Sets, err = entrySets(ctx, tx, r.ID); err != nil {
		return Record{}, 0, fmt.Errorf("load entry: %w", err)
	}
	return r, exerciseID, nil
}

func removeUnusedExercise(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `
		DELETE FROM exercises
		WHERE id = ? AND NOT EXISTS (SELECT 1 FROM entries WHERE exercise_id = ?)`,
		id, id,
	)
	if err != nil {
		return fmt.Errorf("remove unused exercise: %w", err)
	}
	return nil
}

// Backup writes a consistent copy of the database to path, creating its
// directory if needed. It is safe to run while the database is in use.
// It fails with an error wrapping os.ErrExist if path already exists.
func (s *Store) Backup(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("backup to %s: %w", path, os.ErrExist)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("backup: create directory: %w", err)
	}
	// VACUUM INTO writes a compacted snapshot from a single read transaction,
	// so the copy is consistent even if an entry is being added meanwhile.
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("backup to %s: %w", path, err)
	}
	return nil
}

// BackupName returns a file name for a backup taken at t:
// "trainlog-2026-12-19-153045.db".
func BackupName(t time.Time) string {
	return "trainlog-" + t.Format("2006-01-02-150405") + ".db"
}
