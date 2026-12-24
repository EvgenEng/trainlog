package stats

import (
	"slices"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// DayLoad is how hard one training day was. Light entries are left out of
// it: a day with nothing but light entries has no load.
type DayLoad struct {
	Date workout.Date
	// Loaded reports whether the day had at least one entry that is not light.
	Loaded bool
	Volume workout.Weight
	Reps   int
}

// Score is the number the day is compared by: the volume in grams when there
// was any weight on the bar, otherwise the number of repetitions. ByVolume
// tells which of the two it is, because they must not be mixed.
func (d DayLoad) Score() (score int64, byVolume bool) {
	if d.Volume > 0 {
		return int64(d.Volume), true
	}
	return int64(d.Reps), false
}

// Loads works out the load of every day that has entries, oldest first.
func Loads(items []workout.Dated) []DayLoad {
	byDay := make(map[workout.Date]*DayLoad)
	var days []workout.Date
	for _, it := range items {
		l, ok := byDay[it.Date]
		if !ok {
			l = &DayLoad{Date: it.Date}
			byDay[it.Date] = l
			days = append(days, it.Date)
		}
		if it.Light {
			continue
		}
		l.Loaded = true
		l.Volume += it.Volume()
		l.Reps += it.TotalReps()
	}

	slices.SortFunc(days, workout.Date.Compare)
	loads := make([]DayLoad, len(days))
	for i, d := range days {
		loads[i] = *byDay[d]
	}
	return loads
}

// The rules of the hints about recovery. They are a rule of thumb, not
// medical advice.
const (
	// baselineDays is how far back the usual load is taken from.
	baselineDays = 28
	// baselineMin is how many comparable days are needed to know the usual load.
	baselineMin = 4
	// heavyPercent is how much above the usual load a day has to be to count
	// as heavy.
	heavyPercent = 130
	// RunLimit is the number of loaded days in a row after which a lighter
	// day is advised even if none of them was heavy.
	RunLimit = 3
)

// Advice is what to suggest about the next workout.
type Advice int

// The kinds of advice.
const (
	// AdviceNone means there is nothing to say.
	AdviceNone Advice = iota
	// AdviceLightTomorrow is given on a day that has been loaded enough.
	AdviceLightTomorrow
	// AdviceLightToday is given on a day without a workout yet, after a hard stretch.
	AdviceLightToday
)

// Recovery is the advice together with its reason.
type Recovery struct {
	Advice Advice
	// Heavy is set when the reason is one heavy day. Otherwise the reason is
	// Run loaded days in a row.
	Heavy bool
	Run   int
	// Score and Usual compare the heavy day with the usual one, in the units
	// that DayLoad.Score tells; they are set when Heavy is.
	Score, Usual int64
	ByVolume     bool
}

// Recover decides, from the loads of the last weeks, whether today or
// tomorrow should be a light day. loads must be sorted by date.
//
// A day is heavy when its load is 30% above the median of the days of the
// same kind in the previous four weeks, provided there were at least four of
// them. Three loaded days in a row call for a lighter day as well.
func Recover(loads []DayLoad, today workout.Date) Recovery {
	byDate := make(map[workout.Date]DayLoad, len(loads))
	for _, l := range loads {
		byDate[l.Date] = l
	}

	if t, ok := byDate[today]; ok {
		if !t.Loaded {
			return Recovery{} // a light day is already done
		}
		if r := assess(loads, byDate, today); r.Heavy || r.Run >= RunLimit {
			r.Advice = AdviceLightTomorrow
			return r
		}
		return Recovery{}
	}

	yesterday := today.AddDays(-1)
	if y, ok := byDate[yesterday]; ok && y.Loaded {
		if r := assess(loads, byDate, yesterday); r.Heavy || r.Run >= RunLimit {
			r.Advice = AdviceLightToday
			return r
		}
	}
	return Recovery{}
}

// assess looks at day d, which must be a loaded day: whether it was heavy
// and how many loaded days in a row end with it.
func assess(loads []DayLoad, byDate map[workout.Date]DayLoad, d workout.Date) Recovery {
	r := Recovery{Run: 1}
	for prev := d.AddDays(-1); byDate[prev].Loaded; prev = prev.AddDays(-1) {
		r.Run++
	}

	score, byVolume := byDate[d].Score()
	from := d.AddDays(-baselineDays)
	var same []int64
	for _, l := range loads {
		if l.Date.Compare(from) < 0 || l.Date.Compare(d) >= 0 || !l.Loaded {
			continue
		}
		if s, v := l.Score(); v == byVolume && s > 0 {
			same = append(same, s)
		}
	}
	if len(same) < baselineMin {
		return r
	}
	usual := median(same)
	if score*100 >= usual*heavyPercent {
		r.Heavy, r.Score, r.Usual, r.ByVolume = true, score, usual, byVolume
	}
	return r
}

func median(v []int64) int64 {
	v = slices.Clone(v)
	slices.Sort(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}
