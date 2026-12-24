package stats

import (
	"testing"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func TestWeekProgress(t *testing.T) {
	entry := func(d int, line string, light bool) workout.Dated {
		e, err := workout.ParseLine(line)
		if err != nil {
			t.Fatal(err)
		}
		e.Light = light
		return workout.Dated{Date: day(d), Entry: e}
	}
	week := Week(day(19)) // Mon 14 – Sun 20 December
	items := []workout.Dated{
		entry(13, "махи 16 5x20", false), // last week
		entry(14, "махи 16 5x20", false),
		entry(16, "Махи 16 3x20", false),
		entry(17, "планка 3x60s", true), // light: counts for the exercise, not as a day
		entry(17, "планка 2x30s", true),
		entry(19, "отжимания 20+18", false),
		entry(21, "махи 16 5x20", false), // next week
	}
	goals := []workout.Goal{
		{Kind: workout.GoalDays, Target: 4},
		{Exercise: "махи", Kind: workout.GoalReps, Target: 200},
		{Exercise: "Махи", Kind: workout.GoalVolume, Target: 3_200_000},
		{Exercise: "планка", Kind: workout.GoalTime, Target: 600},
		{Exercise: "приседания", Kind: workout.GoalReps, Target: 50},
	}
	got := WeekProgress(goals, items, week)

	wantDone := []int64{3, 160, 2_560_000, 240, 0}
	for i, p := range got {
		if p.Done != wantDone[i] || p.Goal != goals[i] {
			t.Errorf("goal %d: %+v, want done %d", i, p, wantDone[i])
		}
	}
	if got[1].Reached() || got[1].Percent() != 80 || got[1].Left() != 40 {
		t.Errorf("reps: %+v, percent %d, left %d", got[1], got[1].Percent(), got[1].Left())
	}
}

func TestProgressPerDay(t *testing.T) {
	week := Week(day(19)) // ends on Sunday 20th
	p := Progress{Goal: workout.Goal{Exercise: "махи", Kind: workout.GoalReps, Target: 1000}, Done: 640}

	// 360 left over Saturday and Sunday.
	if n, ok := p.PerDay(day(19), week); !ok || n != 180 {
		t.Errorf("PerDay = %d, %v; want 180", n, ok)
	}
	// Rounded up: 360 over three days is 120, and 361 is 121.
	p.Done = 639
	if n, ok := p.PerDay(day(18), week); !ok || n != 121 {
		t.Errorf("PerDay = %d, %v; want 121", n, ok)
	}

	p.Done = 1000
	if _, ok := p.PerDay(day(19), week); ok {
		t.Error("a reached goal has no pace")
	}
	p.Done = 1
	if _, ok := p.PerDay(day(21), week); ok {
		t.Error("a week that is over has no pace")
	}
	days := Progress{Goal: workout.Goal{Kind: workout.GoalDays, Target: 4}, Done: 1}
	if _, ok := days.PerDay(day(19), week); ok {
		t.Error("the goal of days has no pace")
	}
}
