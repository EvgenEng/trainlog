package storage

import (
	"context"
	"fmt"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// SetGoal stores g, replacing the goal that the same exercise had before.
// The goal for the number of days has no exercise and is replaced the same way.
func (s *Store) SetGoal(ctx context.Context, g workout.Goal) error {
	if g.Target <= 0 {
		return fmt.Errorf("set goal: target must be positive, got %d", g.Target)
	}
	key := ""
	if g.Kind != workout.GoalDays {
		key = workout.ExerciseKey(g.Exercise)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO goals (key, name, kind, target) VALUES (?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET name = excluded.name, kind = excluded.kind, target = excluded.target`,
		key, g.Exercise, string(g.Kind), g.Target,
	)
	if err != nil {
		return fmt.Errorf("set goal: %w", err)
	}
	return nil
}

// RemoveGoal deletes the goal of an exercise, or the goal for the number of
// days when exercise is empty. It returns ErrNotFound if there was none.
func (s *Store) RemoveGoal(ctx context.Context, exercise string) error {
	key := ""
	if exercise != "" {
		key = workout.ExerciseKey(exercise)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM goals WHERE key = ?`, key)
	if err != nil {
		return fmt.Errorf("remove goal: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// Goals lists the goals: the one for days first, then the others by name.
func (s *Store) Goals(ctx context.Context) ([]workout.Goal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, kind, target FROM goals ORDER BY key <> '', key`)
	if err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	defer rows.Close()

	var goals []workout.Goal
	for rows.Next() {
		var (
			g    workout.Goal
			kind string
		)
		if err := rows.Scan(&g.Exercise, &kind, &g.Target); err != nil {
			return nil, fmt.Errorf("list goals: %w", err)
		}
		g.Kind = workout.GoalKind(kind)
		goals = append(goals, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	return goals, nil
}
