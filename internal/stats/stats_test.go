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

func item(t *testing.T, d workout.Date, line string) workout.Dated {
	t.Helper()
	e, err := workout.ParseLine(line)
	if err != nil {
		t.Fatal(err)
	}
	return workout.Dated{Date: d, Entry: e}
}

func TestSummarize(t *testing.T) {
	week := Week(date(2026, 12, 19))
	items := []workout.Dated{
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

func TestPersonalRecords(t *testing.T) {
	d := func(day int) workout.Date { return date(2026, 12, day) }
	items := []workout.Dated{
		item(t, d(10), "махи 16 5x20"),
		item(t, d(10), "планка 60s+45s"),
		item(t, d(12), "махи 16 25+20"),
		item(t, d(12), "Махи 24 3x10"), // heavier, fewer reps
		item(t, d(14), "махи 16 25"),   // ties the set record: the 12th keeps it
		item(t, d(14), "планка 90s"),
		item(t, d(15), "отжимания 20+18"),
	}

	got := PersonalRecords(items)
	want := []Records{
		{
			Name: "махи", Days: 3,
			Weight:  Best[workout.Weight]{24 * workout.Kilogram, d(12)},
			SetReps: Best[int]{25, d(12)},
			DayReps: Best[int]{100, d(10)}, // 100 on the 10th beats 75 on the 12th
			// 12th: 45×16 + 30×24 = 1440 kg, less than 100×16 on the 10th.
			DayVolume: Best[workout.Weight]{1600 * workout.Kilogram, d(10)},
		},
		{
			Name: "планка", Days: 2,
			SetDuration: Best[time.Duration]{90 * time.Second, d(14)},
			DayDuration: Best[time.Duration]{105 * time.Second, d(10)},
		},
		{
			Name: "отжимания", Days: 1,
			SetReps: Best[int]{20, d(15)},
			DayReps: Best[int]{38, d(15)},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PersonalRecords:\n got  %+v\n want %+v", got, want)
	}

	if !got[0].Weight.Set() || got[2].Weight.Set() {
		t.Error("Best.Set is wrong")
	}
	if len(PersonalRecords(nil)) != 0 {
		t.Error("records from no items")
	}
}
