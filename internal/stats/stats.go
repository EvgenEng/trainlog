package stats

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Item is an entry together with the day it was done on.
type Item struct {
	Date  workout.Date
	Entry workout.Entry
}

// Totals is the work done over some set of entries.
type Totals struct {
	Days     int // distinct days with at least one entry
	Reps     int
	Volume   workout.Weight
	Duration time.Duration
}

// ExerciseTotals is Totals for a single exercise.
type ExerciseTotals struct {
	Name string
	Totals
}

// Summary describes the work done in a period.
type Summary struct {
	Totals
	Exercises []ExerciseTotals // most voluminous first
}

// Summarize aggregates the items that fall within p and ignores the rest.
func Summarize(items []Item, p Period) Summary {
	type acc struct {
		ExerciseTotals
		days map[workout.Date]struct{}
	}
	var (
		days      = make(map[workout.Date]struct{})
		exercises = make(map[string]*acc)
		order     []string
		s         Summary
	)

	for _, it := range items {
		if !p.Contains(it.Date) {
			continue
		}
		e := it.Entry
		days[it.Date] = struct{}{}
		s.add(e)

		key := workout.ExerciseKey(e.Exercise)
		a, ok := exercises[key]
		if !ok {
			a = &acc{ExerciseTotals: ExerciseTotals{Name: e.Exercise}, days: make(map[workout.Date]struct{})}
			exercises[key] = a
			order = append(order, key)
		}
		a.add(e)
		a.days[it.Date] = struct{}{}
	}

	s.Days = len(days)
	for _, key := range order {
		a := exercises[key]
		a.Days = len(a.days)
		s.Exercises = append(s.Exercises, a.ExerciseTotals)
	}
	// Stable sort keeps first-seen order among equals.
	slices.SortStableFunc(s.Exercises, func(a, b ExerciseTotals) int {
		return cmp.Or(
			cmp.Compare(b.Volume, a.Volume),
			cmp.Compare(b.Reps, a.Reps),
			cmp.Compare(b.Duration, a.Duration),
		)
	})
	return s
}

func (t *Totals) add(e workout.Entry) {
	t.Reps += e.TotalReps()
	t.Volume += e.Volume()
	t.Duration += e.TotalDuration()
}

// Change returns the relative change from prev to cur in percent, rounded
// to the nearest integer. ok is false when there is nothing to compare with.
func Change[T ~int | ~int64](cur, prev T) (percent int, ok bool) {
	if prev == 0 {
		return 0, false
	}
	return int(math.Round(float64(cur-prev) * 100 / float64(prev))), true
}
