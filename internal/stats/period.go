// Package stats aggregates workout entries over calendar periods.
package stats

import (
	"time"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Period is an inclusive range of days.
type Period struct {
	From, To workout.Date
}

// Week returns the Monday-to-Sunday week that contains d.
func Week(d workout.Date) Period {
	// Go counts weeks from Sunday; shift so that Monday is day 0.
	offset := (int(d.Weekday()) + 6) % 7
	from := d.AddDays(-offset)
	return Period{From: from, To: from.AddDays(6)}
}

// Month returns the calendar month that contains d.
func Month(d workout.Date) Period {
	from := workout.Date{Year: d.Year, Month: d.Month, Day: 1}
	next := workout.DateOf(from.Time().AddDate(0, 1, 0))
	return Period{From: from, To: next.AddDays(-1)}
}

// Days returns the number of days in the period.
func (p Period) Days() int {
	return int(p.To.Time().Sub(p.From.Time())/(24*time.Hour)) + 1
}

// Contains reports whether d falls within the period.
func (p Period) Contains(d workout.Date) bool {
	return d.Compare(p.From) >= 0 && d.Compare(p.To) <= 0
}

// Truncate shortens the period to at most n days from its start.
func (p Period) Truncate(n int) Period {
	if n < p.Days() {
		p.To = p.From.AddDays(n - 1)
	}
	return p
}
