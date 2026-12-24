package stats

import (
	"slices"
	"testing"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func day(n int) workout.Date { return workout.Date{Year: 2026, Month: 12, Day: n} }

// vol is a loaded day with the given volume in kilograms.
func vol(n int, kg workout.Weight) DayLoad {
	return DayLoad{Date: day(n), Loaded: true, Volume: kg * workout.Kilogram, Reps: 100}
}

func TestLoads(t *testing.T) {
	parse := func(line string, d int, light bool) workout.Dated {
		e, err := workout.ParseLine(line)
		if err != nil {
			t.Fatal(err)
		}
		e.Light = light
		return workout.Dated{Date: day(d), Entry: e}
	}
	items := []workout.Dated{
		parse("растяжка 3x60s", 18, true),
		parse("махи 16 5x20", 17, false),
		parse("отжимания 20", 17, false),
		parse("растяжка 2x45s", 17, true),
		parse("махи 16 2x20", 18, false),
		parse("прогулка 40m", 15, true),
	}
	want := []DayLoad{
		{Date: day(15)},
		{Date: day(17), Loaded: true, Volume: 1600 * workout.Kilogram, Reps: 120}, // 5x20 at 16 kg
		{Date: day(18), Loaded: true, Volume: 640 * workout.Kilogram, Reps: 40},   // 2x20 at 16 kg
	}
	if got := Loads(items); !slices.Equal(got, want) {
		t.Errorf("Loads =\n%+v\nwant\n%+v", got, want)
	}
}

func TestRecover(t *testing.T) {
	// A usual month: four days of about 1000 kg.
	usual := []DayLoad{vol(2, 900), vol(5, 1000), vol(9, 1000), vol(12, 1100)}
	with := func(extra ...DayLoad) []DayLoad { return append(slices.Clone(usual), extra...) }

	tests := []struct {
		name  string
		loads []DayLoad
		today int
		want  Recovery
	}{
		{"nothing at all", nil, 19, Recovery{}},
		{
			"a heavy day today",
			with(vol(19, 1400)), 19,
			Recovery{Advice: AdviceLightTomorrow, Heavy: true, Run: 1, Score: 1_400_000, Usual: 1_000_000, ByVolume: true},
		},
		{"just below the line", with(vol(19, 1299)), 19, Recovery{}},
		{
			"exactly on the line",
			with(vol(19, 1300)), 19,
			Recovery{Advice: AdviceLightTomorrow, Heavy: true, Run: 1, Score: 1_300_000, Usual: 1_000_000, ByVolume: true},
		},
		{"an ordinary day", with(vol(19, 1000)), 19, Recovery{}},
		{"too little history to call a day heavy", []DayLoad{vol(10, 1000), vol(12, 1000), vol(19, 3000)}, 19, Recovery{}},
		{
			"the day after a heavy one, before training",
			with(vol(18, 1500)), 19,
			Recovery{Advice: AdviceLightToday, Heavy: true, Run: 1, Score: 1_500_000, Usual: 1_000_000, ByVolume: true},
		},
		{"the heavy day was two days ago", with(vol(17, 1500)), 19, Recovery{}},
		{"trained again after a heavy day, not heavy", with(vol(18, 1500), vol(19, 900)), 19, Recovery{Run: 0}},
		{
			"three loaded days in a row",
			with(vol(17, 1000), vol(18, 1000), vol(19, 1000)), 19,
			Recovery{Advice: AdviceLightTomorrow, Run: 3},
		},
		{
			"three days in a row, now a free morning",
			with(vol(16, 1000), vol(17, 1000), vol(18, 1000)), 19,
			Recovery{Advice: AdviceLightToday, Run: 3},
		},
		{"two days in a row are fine", with(vol(18, 1000), vol(19, 1000)), 19, Recovery{}},
		{
			"a light day breaks the run",
			with(vol(16, 1000), vol(17, 1000), DayLoad{Date: day(18)}, vol(19, 1000)), 19,
			Recovery{},
		},
		{"a light day today after a heavy one", with(vol(18, 1500), DayLoad{Date: day(19)}), 19, Recovery{}},
		{"only a light day yesterday", with(DayLoad{Date: day(18)}), 19, Recovery{}},
		{
			"bodyweight days are compared by reps",
			[]DayLoad{
				{Date: day(5), Loaded: true, Reps: 50},
				{Date: day(8), Loaded: true, Reps: 60},
				{Date: day(10), Loaded: true, Reps: 40},
				{Date: day(12), Loaded: true, Reps: 50},
				{Date: day(19), Loaded: true, Reps: 80},
			},
			19,
			Recovery{Advice: AdviceLightTomorrow, Heavy: true, Run: 1, Score: 80, Usual: 50},
		},
		{
			"days of another kind are not the usual ones",
			[]DayLoad{
				{Date: day(5), Loaded: true, Reps: 50},
				{Date: day(8), Loaded: true, Reps: 60},
				{Date: day(10), Loaded: true, Reps: 40},
				{Date: day(12), Loaded: true, Reps: 50},
				vol(19, 5000),
			},
			19,
			Recovery{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Recover(tt.loads, day(tt.today)); got != tt.want {
				t.Errorf("Recover = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRecoverUsesFourWeeks(t *testing.T) {
	// The four small days are five weeks old: they are not the usual load any more.
	old := []DayLoad{
		{Date: workout.Date{Year: 2026, Month: 11, Day: 5}, Loaded: true, Volume: 100 * workout.Kilogram},
		{Date: workout.Date{Year: 2026, Month: 11, Day: 6}, Loaded: true, Volume: 100 * workout.Kilogram},
		{Date: workout.Date{Year: 2026, Month: 11, Day: 7}, Loaded: true, Volume: 100 * workout.Kilogram},
		{Date: workout.Date{Year: 2026, Month: 11, Day: 8}, Loaded: true, Volume: 100 * workout.Kilogram},
		vol(19, 1000),
	}
	if got := Recover(old, day(19)); got != (Recovery{}) {
		t.Errorf("Recover = %+v, want nothing", got)
	}
}
