package stats

import (
	"slices"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Streak describes days in a row with at least one entry.
type Streak struct {
	// Current is the length of the run that ends today. A run that ended
	// yesterday still counts: the day is not over, so it can be continued.
	Current int
	// Longest is the longest run ever, the current one included.
	Longest int
	// Today reports whether there is an entry for today. When it is false and
	// Current is positive, the run is alive but needs a workout today.
	Today bool
}

// Streaks measures the runs of consecutive days in days. The days may come in
// any order and may repeat; days after today are ignored.
func Streaks(days []workout.Date, today workout.Date) Streak {
	days = slices.DeleteFunc(slices.Clone(days), func(d workout.Date) bool { return d.Compare(today) > 0 })
	slices.SortFunc(days, workout.Date.Compare)
	days = slices.Compact(days)

	var s Streak
	run := 0
	for i, d := range days {
		if i > 0 && days[i-1].AddDays(1) == d {
			run++
		} else {
			run = 1
		}
		s.Longest = max(s.Longest, run)
	}

	if n := len(days); n > 0 {
		last := days[n-1]
		s.Today = last == today
		if s.Today || last == today.AddDays(-1) {
			s.Current = run
		}
	}
	return s
}
