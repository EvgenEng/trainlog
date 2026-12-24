package stats

import (
	"github.com/EvgenEng/trainlog/internal/workout"
)

// Progress is how far a weekly goal has come.
type Progress struct {
	workout.Goal
	// Done is what has been done, in the units of Goal.Target.
	Done int64
}

// Reached reports whether the goal is met.
func (p Progress) Reached() bool { return p.Done >= p.Target }

// Percent is the share of the goal that is done, rounded down. It goes over
// 100 when the goal is exceeded.
func (p Progress) Percent() int {
	return int(p.Done * 100 / p.Target)
}

// Left is what is still to do, never negative.
func (p Progress) Left() int64 { return max(p.Target-p.Done, 0) }

// PerDay is how much has to be done on each remaining day of the week,
// today included, to reach the goal; it is rounded up. ok is false when
// there is nothing left to do, the week is over or the goal is for days.
func (p Progress) PerDay(today workout.Date, week Period) (n int64, ok bool) {
	if p.Kind == workout.GoalDays || p.Left() == 0 || !week.Contains(today) {
		return 0, false
	}
	left := int64(Period{From: today, To: week.To}.Days())
	return (p.Left() + left - 1) / left, true
}

// WeekProgress measures goals against the entries of one week. Light entries
// count towards the goals of their exercises, but a light day is not a
// training day for the goal of days.
func WeekProgress(goals []workout.Goal, items []workout.Dated, week Period) []Progress {
	progress := make([]Progress, len(goals))
	for i, g := range goals {
		progress[i].Goal = g
	}

	days := make(map[workout.Date]struct{})
	for _, it := range items {
		if !week.Contains(it.Date) {
			continue
		}
		if !it.Light {
			days[it.Date] = struct{}{}
		}
		key := workout.ExerciseKey(it.Exercise)
		for i := range progress {
			g := &progress[i]
			if g.Kind == workout.GoalDays || workout.ExerciseKey(g.Exercise) != key {
				continue
			}
			switch g.Kind {
			case workout.GoalReps:
				g.Done += int64(it.TotalReps())
			case workout.GoalVolume:
				g.Done += int64(it.Volume())
			case workout.GoalTime:
				g.Done += int64(it.TotalDuration().Seconds())
			}
		}
	}
	for i := range progress {
		if progress[i].Kind == workout.GoalDays {
			progress[i].Done = int64(len(days))
		}
	}
	return progress
}
