package stats

import (
	"testing"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func TestSparkline(t *testing.T) {
	tests := []struct {
		in   []int
		want string
	}{
		{nil, ""},
		{[]int{0, 0, 0}, "▁▁▁"},
		{[]int{5}, "█"},
		{[]int{0, 1, 2, 3, 4, 5, 6, 7}, "▁▂▃▄▅▆▇█"},
		{[]int{100, 50, 0, 100}, "█▅▁█"},
		// A small value next to a large one is still above zero.
		{[]int{1, 1000, 0}, "▂█▁"},
		{[]int{10, 10, 10}, "███"},
	}
	for _, tt := range tests {
		if got := Sparkline(tt.in); got != tt.want {
			t.Errorf("Sparkline(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
	// It works on durations and weights, which are not plain ints.
	if got := Sparkline([]time.Duration{0, time.Minute, 2 * time.Minute}); got != "▁▅█" {
		t.Errorf("Sparkline of durations = %q", got)
	}
	if got := Sparkline([]workout.Weight{0, 16 * workout.Kilogram}); got != "▁█" {
		t.Errorf("Sparkline of weights = %q", got)
	}
}

func TestSparklineNeverIndexesOutOfRange(t *testing.T) {
	// Large values must not overflow the scaling arithmetic.
	big := int64(1) << 60
	if got := Sparkline([]int64{big, big / 2, 1}); len([]rune(got)) != 3 {
		t.Errorf("Sparkline of large values = %q", got)
	}
}

func TestSeries(t *testing.T) {
	d := func(day int) workout.Date { return workout.Date{Year: 2026, Month: 12, Day: day} }
	entry := func(day int, line string) workout.Dated {
		e, err := workout.ParseLine(line)
		if err != nil {
			t.Fatal(err)
		}
		return workout.Dated{Date: d(day), Entry: e}
	}
	items := []workout.Dated{
		entry(1, "махи 16 5x20"),  // week of 30 Nov
		entry(2, "махи 16 5x10"),  // same week
		entry(15, "махи 16 3x10"), // week of 14 Dec; the week of 7 Dec is empty
	}
	before := func(p Period) Period { return Week(p.From.AddDays(-1)) }
	last := Week(d(19))

	series := Series(items, last, 3, before)
	if len(series) != 3 {
		t.Fatalf("len = %d", len(series))
	}
	got := []int{series[0].Reps, series[1].Reps, series[2].Reps}
	if want := []int{150, 0, 30}; got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("reps by week = %v, want %v", got, want)
	}
	if n := ActivePeriods(series); n != 2 {
		t.Errorf("ActivePeriods = %d, want 2", n)
	}
	if oldest := Oldest(last, 3, before); oldest != Week(d(1)) {
		t.Errorf("Oldest = %v, want %v", oldest, Week(d(1)))
	}
	if oldest := Oldest(last, 1, before); oldest != last {
		t.Errorf("Oldest of one = %v", oldest)
	}
}
