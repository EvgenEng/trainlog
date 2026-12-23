package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/workout"
)

var monthsGenitive = [...]string{
	"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

var weekdays = [...]string{
	"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота",
}

// plural picks the Russian word form for n: 1 повтор, 2 повтора, 5 повторов.
func plural(n int, one, few, many string) string {
	n %= 100
	switch {
	case n >= 11 && n <= 14:
		return many
	case n%10 == 1:
		return one
	case n%10 >= 2 && n%10 <= 4:
		return few
	default:
		return many
	}
}

func countOf(n int, one, few, many string) string {
	return strconv.Itoa(n) + " " + plural(n, one, few, many)
}

func formatReps(n int) string {
	return countOf(n, "повтор", "повтора", "повторов")
}

// dayMonth renders "19 декабря", adding the year when it differs from today's.
func dayMonth(d, today workout.Date) string {
	s := strconv.Itoa(d.Day) + " " + monthsGenitive[d.Month-1]
	if d.Year != today.Year {
		s += " " + strconv.Itoa(d.Year)
	}
	return s
}

// dayTitle renders a heading like "Сегодня, суббота, 19 декабря".
func dayTitle(d, today workout.Date) string {
	weekday := weekdays[d.Weekday()]
	switch d {
	case today:
		return "Сегодня, " + weekday + ", " + dayMonth(d, today)
	case today.AddDays(-1):
		return "Вчера, " + weekday + ", " + dayMonth(d, today)
	default:
		return capitalize(weekday) + ", " + dayMonth(d, today)
	}
}

func capitalize(s string) string {
	for i := range s {
		if i > 0 {
			return strings.ToUpper(s[:i]) + s[i:]
		}
	}
	return strings.ToUpper(s)
}

// summary renders an entry on one line:
// "махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг".
func summary(e workout.Entry) string {
	parts := []string{e.Exercise}
	if e.Weight > 0 {
		parts = append(parts, e.Weight.String())
	}
	parts = append(parts, e.FormatSets())
	return strings.Join(parts, ", ") + " — " + strings.Join(totals(e), ", ")
}

func totals(e workout.Entry) []string {
	if e.Timed() {
		return []string{workout.FormatDuration(e.TotalDuration())}
	}
	t := []string{formatReps(e.TotalReps())}
	if v := e.Volume(); v > 0 {
		t = append(t, "объём "+v.String())
	}
	return t
}

// parseDay understands the ways people name a day in a terminal:
// "сегодня", "вчера", "позавчера", "2026-12-18", "18.12.2026" and "18.12".
func parseDay(s string, today workout.Date) (workout.Date, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "сегодня", "today":
		return today, nil
	case "вчера", "yesterday":
		return today.AddDays(-1), nil
	case "позавчера":
		return today.AddDays(-2), nil
	}

	for _, layout := range []string{time.DateOnly, "02.01.2006", "2.1.2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return workout.DateOf(t), nil
		}
	}
	for _, layout := range []string{"02.01", "2.1"} {
		if t, err := time.Parse(layout, s); err == nil {
			d := workout.Date{Year: today.Year, Month: t.Month(), Day: t.Day()}
			if d.AddDays(0) != d { // 29.02 in a non-leap year
				break
			}
			return d, nil
		}
	}
	return workout.Date{}, fmt.Errorf("не понимаю дату %q: пишите сегодня, вчера, 18.12 или 2026-12-18", s)
}

// namedString is a string flag whose value placeholder in help output is
// name rather than pflag's default "string": "--date date", "--db file".
type namedString struct {
	value *string
	name  string
}

func (f namedString) String() string     { return *f.value }
func (f namedString) Set(v string) error { *f.value = v; return nil }
func (f namedString) Type() string       { return f.name }

// streakLine renders the run of training days: "Серия: 5 дней подряд (рекорд)".
// It is empty for a run shorter than two days, which is not yet worth a line.
func streakLine(s stats.Streak) string {
	if s.Current < 2 {
		return ""
	}
	line := "Серия: " + countOf(s.Current, "день", "дня", "дней") + " подряд"
	if s.Current >= s.Longest {
		line += " (рекорд)"
	} else {
		line += " (лучшая: " + strconv.Itoa(s.Longest) + ")"
	}
	if !s.Today {
		line += " — сегодня её можно продолжить"
	}
	return line
}
