package stats

import (
	"math"
	"strings"

	"github.com/EvgenEng/trainlog/internal/workout"
)

// Series summarizes n consecutive periods that end with last, oldest first.
// before returns the period that precedes a given one.
func Series(items []workout.Dated, last Period, n int, before func(Period) Period) []Summary {
	out := make([]Summary, n)
	p := last
	for i := n - 1; i >= 0; i-- {
		out[i] = Summarize(items, p)
		p = before(p)
	}
	return out
}

// Oldest returns the period that is n-1 periods before last, so that
// Series(items, last, n, before) reads exactly the days from its start.
func Oldest(last Period, n int, before func(Period) Period) Period {
	p := last
	for range n - 1 {
		p = before(p)
	}
	return p
}

// ActivePeriods counts the summaries that have any training in them.
func ActivePeriods(series []Summary) int {
	var n int
	for _, s := range series {
		if s.Days > 0 {
			n++
		}
	}
	return n
}

var sparkRunes = []rune("▁▂▃▄▅▆▇█")

// Sparkline draws values as a row of bars, scaled so that the largest value
// is the tallest. Zero is always the lowest bar and anything above zero is
// at least one step higher, so a quiet period is not mistaken for none.
func Sparkline[T ~int | ~int64](values []T) string {
	var peak T
	for _, v := range values {
		peak = max(peak, v)
	}

	var b strings.Builder
	for _, v := range values {
		level := 0
		if v > 0 {
			// The seven bars above the lowest one divide the range evenly;
			// the float arithmetic cannot overflow on large totals.
			level = int(math.Ceil(float64(v) / float64(peak) * float64(len(sparkRunes)-1)))
			level = min(max(level, 1), len(sparkRunes)-1)
		}
		b.WriteRune(sparkRunes[level])
	}
	return b.String()
}
