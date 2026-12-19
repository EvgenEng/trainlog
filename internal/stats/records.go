package stats

import (
	"cmp"
	"slices"
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Best is a record value and the day it was first reached.
type Best[T cmp.Ordered] struct {
	Value T
	Date  workout.Date
}

// Set reports whether a record has been set at all.
func (b Best[T]) Set() bool {
	var zero T
	return b.Value != zero
}

// offer updates the record if v beats it. A tie does not count: the record
// belongs to the day it was first reached.
func (b *Best[T]) offer(v T, d workout.Date) {
	if v > b.Value {
		b.Value, b.Date = v, d
	}
}

// Records holds the personal bests for one exercise.
type Records struct {
	Name string
	Days int

	Weight      Best[workout.Weight] // heaviest load used
	SetReps     Best[int]            // most reps in one set
	DayReps     Best[int]            // most reps in one day
	DayVolume   Best[workout.Weight] // most load moved in one day
	SetDuration Best[time.Duration]  // longest timed set
	DayDuration Best[time.Duration]  // most time in one day
}

// PersonalRecords computes records per exercise, most practiced first.
// items must be sorted by date: totals per day are accumulated as days go by.
func PersonalRecords(items []workout.Dated) []Records {
	type state struct {
		Records
		day      workout.Date
		dayTotal Totals
	}
	var (
		byKey = make(map[string]*state)
		order []string
	)

	// closeDay settles the per-day records of the day that has just ended.
	closeDay := func(st *state) {
		st.Days++
		st.DayReps.offer(st.dayTotal.Reps, st.day)
		st.DayVolume.offer(st.dayTotal.Volume, st.day)
		st.DayDuration.offer(st.dayTotal.Duration, st.day)
	}

	for _, it := range items {
		e := it.Entry
		key := workout.ExerciseKey(e.Exercise)
		st, ok := byKey[key]
		if !ok {
			st = &state{Records: Records{Name: e.Exercise}, day: it.Date}
			byKey[key] = st
			order = append(order, key)
		}
		if st.day != it.Date {
			closeDay(st)
			st.day, st.dayTotal = it.Date, Totals{}
		}

		st.dayTotal.add(e)
		st.Weight.offer(e.Weight, it.Date)
		for _, set := range e.Sets {
			st.SetReps.offer(set.Reps, it.Date)
			st.SetDuration.offer(set.Duration, it.Date)
		}
	}

	records := make([]Records, 0, len(order))
	for _, key := range order {
		st := byKey[key]
		closeDay(st)
		records = append(records, st.Records)
	}
	slices.SortStableFunc(records, func(a, b Records) int {
		return cmp.Compare(b.Days, a.Days)
	})
	return records
}
