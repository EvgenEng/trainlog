package stats

import (
	"reflect"
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func date(y int, m time.Month, d int) workout.Date { return workout.Date{Year: y, Month: m, Day: d} }

func TestWeek(t *testing.T) {
	tests := []struct {
		d    workout.Date
		want Period
	}{
		{date(2026, 12, 19), Period{date(2026, 12, 14), date(2026, 12, 20)}}, // Saturday
		{date(2026, 12, 14), Period{date(2026, 12, 14), date(2026, 12, 20)}}, // Monday
		{date(2026, 12, 20), Period{date(2026, 12, 14), date(2026, 12, 20)}}, // Sunday
		{date(2026, 12, 31), Period{date(2026, 12, 28), date(2027, 1, 3)}},   // across the new year
	}
	for _, tt := range tests {
		got := Week(tt.d)
		if got != tt.want {
			t.Errorf("Week(%v) = %v, want %v", tt.d, got, tt.want)
		}
		if got.Days() != 7 || !got.Contains(tt.d) {
			t.Errorf("Week(%v) = %v: %d days, contains=%t", tt.d, got, got.Days(), got.Contains(tt.d))
		}
	}
}

func TestMonth(t *testing.T) {
	tests := []struct {
		d        workout.Date
		wantTo   workout.Date
		wantDays int
	}{
		{date(2026, 12, 19), date(2026, 12, 31), 31},
		{date(2026, 2, 10), date(2026, 2, 28), 28},
		{date(2028, 2, 29), date(2028, 2, 29), 29},
		{date(2026, 4, 1), date(2026, 4, 30), 30},
	}
	for _, tt := range tests {
		got := Month(tt.d)
		if got.From != (workout.Date{Year: tt.d.Year, Month: tt.d.Month, Day: 1}) || got.To != tt.wantTo || got.Days() != tt.wantDays {
			t.Errorf("Month(%v) = %v (%d days)", tt.d, got, got.Days())
		}
	}
}

func TestTruncate(t *testing.T) {
	p := Month(date(2026, 3, 15))
	if got := p.Truncate(10); got.To != date(2026, 3, 10) {
		t.Errorf("Truncate(10) = %v", got)
	}
	if got := p.Truncate(40); got != p {
		t.Errorf("Truncate beyond length changed the period: %v", got)
	}
	// February is shorter than the 31-day span it is compared against.
	if got := Month(date(2026, 2, 1)).Truncate(31); got.To != date(2026, 2, 28) {
		t.Errorf("February truncated to 31 days: %v", got)
	}
}

func item(t *testing.T, d workout.Date, line string) Item {
	t.Helper()
	e, err := workout.ParseLine(line)
	if err != nil {
		t.Fatal(err)
	}
	return Item{Date: d, Entry: e}
}

func TestSummarize(t *testing.T) {
	week := Week(date(2026, 12, 19))
	items := []Item{
		item(t, date(2026, 12, 13), "махи 16 5x20"), // previous week, ignored
		item(t, date(2026, 12, 14), "планка 3x60s"),
		item(t, date(2026, 12, 14), "отжимания 20+18"),
		item(t, date(2026, 12, 14), "махи 16 3x10"),
		item(t, date(2026, 12, 16), "Махи 16 5x20"),
		item(t, date(2026, 12, 16), "гоблет присед 16 4x12"),
		item(t, date(2026, 12, 19), "отжимания 25"),
	}

	got := Summarize(items, week)
	want := Summary{
		Totals: Totals{Days: 3, Reps: 30 + 38 + 100 + 48 + 25, Volume: (130 + 48) * 16 * workout.Kilogram, Duration: 3 * time.Minute},
		Exercises: []ExerciseTotals{
			{Name: "махи", Totals: Totals{Days: 2, Reps: 130, Volume: 130 * 16 * workout.Kilogram}},
			{Name: "гоблет присед", Totals: Totals{Days: 1, Reps: 48, Volume: 48 * 16 * workout.Kilogram}},
			{Name: "отжимания", Totals: Totals{Days: 2, Reps: 63}},
			{Name: "планка", Totals: Totals{Days: 1, Duration: 3 * time.Minute}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Summarize:\n got  %+v\n want %+v", got, want)
	}

	if empty := Summarize(nil, week); !reflect.DeepEqual(empty, Summary{}) {
		t.Errorf("Summarize(nil) = %+v", empty)
	}
}

func TestChange(t *testing.T) {
	tests := []struct {
		cur, prev   int
		wantPercent int
		wantOK      bool
	}{
		{108, 100, 8, true},
		{95, 100, -5, true},
		{100, 100, 0, true},
		{0, 50, -100, true},
		{1, 3, -67, true},
		{2, 3, -33, true},
		{50, 0, 0, false},
		{0, 0, 0, false},
	}
	for _, tt := range tests {
		got, ok := Change(tt.cur, tt.prev)
		if got != tt.wantPercent || ok != tt.wantOK {
			t.Errorf("Change(%d, %d) = %d, %t; want %d, %t", tt.cur, tt.prev, got, ok, tt.wantPercent, tt.wantOK)
		}
	}

	if got, _ := Change(1500*workout.Kilogram, 1000*workout.Kilogram); got != 50 {
		t.Errorf("Change on Weight = %d, want 50", got)
	}
	if got, _ := Change(90*time.Second, time.Minute); got != 50 {
		t.Errorf("Change on Duration = %d, want 50", got)
	}
}
