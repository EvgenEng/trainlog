package stats

import (
	"testing"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func TestStreaks(t *testing.T) {
	today := workout.Date{Year: 2026, Month: 12, Day: 19}
	d := func(day int) workout.Date { return workout.Date{Year: 2026, Month: 12, Day: day} }

	tests := []struct {
		name string
		days []workout.Date
		want Streak
	}{
		{"no entries", nil, Streak{}},
		{"only today", []workout.Date{d(19)}, Streak{Current: 1, Longest: 1, Today: true}},
		{"three days ending today", []workout.Date{d(17), d(18), d(19)}, Streak{Current: 3, Longest: 3, Today: true}},
		{"ended yesterday is still alive", []workout.Date{d(16), d(17), d(18)}, Streak{Current: 3, Longest: 3}},
		{"ended the day before yesterday is broken", []workout.Date{d(15), d(16), d(17)}, Streak{Current: 0, Longest: 3}},
		{"a gap splits the runs", []workout.Date{d(1), d(2), d(3), d(4), d(8), d(9)}, Streak{Current: 0, Longest: 4}},
		{"the longest run is in the past", []workout.Date{d(1), d(2), d(3), d(4), d(18), d(19)}, Streak{Current: 2, Longest: 4, Today: true}},
		{"unsorted with repeats", []workout.Date{d(19), d(17), d(18), d(18), d(17)}, Streak{Current: 3, Longest: 3, Today: true}},
		{"days after today are ignored", []workout.Date{d(18), d(19), d(20), d(21)}, Streak{Current: 2, Longest: 2, Today: true}},
		{"across a month and a year", []workout.Date{{Year: 2025, Month: 12, Day: 30}, {Year: 2025, Month: 12, Day: 31}, {Year: 2026, Month: 1, Day: 1}}, Streak{Longest: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := append([]workout.Date(nil), tt.days...)
			if got := Streaks(in, today); got != tt.want {
				t.Errorf("Streaks = %+v, want %+v", got, tt.want)
			}
			for i := range in {
				if in[i] != tt.days[i] {
					t.Fatal("Streaks changed its argument")
				}
			}
		})
	}
}

func TestStreaksAcrossTheYearBoundary(t *testing.T) {
	today := workout.Date{Year: 2026, Month: 1, Day: 2}
	days := []workout.Date{{Year: 2025, Month: 12, Day: 31}, {Year: 2026, Month: 1, Day: 1}, today}
	if got := Streaks(days, today); got != (Streak{Current: 3, Longest: 3, Today: true}) {
		t.Errorf("Streaks = %+v", got)
	}
}
