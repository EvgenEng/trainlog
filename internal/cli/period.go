package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/workout"
)

// periodKind describes a kind of calendar period that week and month share
// the command implementation for.
type periodKind struct {
	use, alias, short, example string
	of                         func(workout.Date) stats.Period
	title                      func(p stats.Period, today workout.Date) string
	// trend is how many periods the sparklines cover, and trendName names
	// that many of them: "8 недель".
	trend     int
	trendName func(n int) string
	// goals says that the current period shows the weekly goals.
	goals bool
}

var weekKind = periodKind{
	use:   "week",
	alias: "w",
	short: "Статистика за неделю и сравнение с прошлой",
	example: `  trainlog week
  trainlog week --date 01.12`,
	of:    stats.Week,
	goals: true,
	trend: 8,
	trendName: func(n int) string {
		return countOf(n, "неделя", "недели", "недель")
	},
	title: func(p stats.Period, today workout.Date) string {
		_, n := p.From.Time().ISOWeek()
		s := "Неделя " + strconv.Itoa(n) + ": " + formatRange(p, today)
		if p.Contains(today) {
			s += fmt.Sprintf(" (идёт %d-й день)", stats.Period{From: p.From, To: today}.Days())
		}
		return s
	},
}

var monthKind = periodKind{
	use:   "month",
	alias: "m",
	short: "Статистика за месяц и сравнение с прошлым",
	example: `  trainlog month
  trainlog month --date 01.11`,
	of:    stats.Month,
	trend: 6,
	trendName: func(n int) string {
		return countOf(n, "месяц", "месяца", "месяцев")
	},
	title: func(p stats.Period, today workout.Date) string {
		s := monthsNominative[p.From.Month-1] + " " + strconv.Itoa(p.From.Year)
		if p.Contains(today) {
			s += fmt.Sprintf(" (идёт %d-й день из %d)", today.Day, p.Days())
		}
		return s
	},
}

var monthsNominative = [...]string{
	"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
	"Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь",
}

func newPeriodCmd(s *session, kind periodKind) *cobra.Command {
	var day string

	cmd := &cobra.Command{
		Use:     kind.use,
		Aliases: []string{kind.alias},
		Short:   kind.short,
		Long: kind.short + `.

Пока период не закончился, он сравнивается с тем же числом дней
предыдущего периода: середина недели — с серединой прошлой, а не с ней целиком.`,
		Example: kind.example,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			today := s.today()
			date, err := parseDay(day, today)
			if err != nil {
				return err
			}

			cur := kind.of(date)
			if cur.From.Compare(today) > 0 {
				return errors.New("этот период ещё не начался")
			}
			prev := kind.of(cur.From.AddDays(-1))
			base := prev
			if cur.Contains(today) {
				base = prev.Truncate(stats.Period{From: cur.From, To: today}.Days())
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			before := func(p stats.Period) stats.Period { return kind.of(p.From.AddDays(-1)) }
			oldest := stats.Oldest(cur, kind.trend, before)
			records, err := store.Entries(cmd.Context(), oldest.From, cur.To)
			if err != nil {
				return err
			}
			items := dated(records)

			var extra []string
			if kind.goals && cur.Contains(today) {
				goals, err := store.Goals(cmd.Context())
				if err != nil {
					return err
				}
				if len(goals) > 0 {
					extra = append(extra, "Цели на неделю")
					extra = append(extra, goalTable(stats.WeekProgress(goals, items, cur), today, cur)...)
				}
			}
			series := stats.Series(items, cur, kind.trend, before)
			if stats.ActivePeriods(series) >= 2 {
				if len(extra) > 0 {
					extra = append(extra, "")
				}
				extra = append(extra, trendLines(series, kind.trendName(kind.trend))...)
			}
			if cur.Contains(today) {
				streak, err := currentStreak(cmd.Context(), store, today)
				if err != nil {
					return err
				}
				if streak != "" {
					if len(extra) > 0 {
						extra = append(extra, "")
					}
					extra = append(extra, streak)
				}
			}
			return printPeriod(cmd.OutOrStdout(), kind.title(cur, today), formatRange(base, today),
				stats.Summarize(items, cur), stats.Summarize(items, base), extra)
		},
	}
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "любой день нужного периода: 01.12, 2026-12-01")

	return cmd
}

// printPeriod prints the statistics of a period. The extra lines, if any, go
// after them, set off by an empty line.
func printPeriod(w io.Writer, title, baseRange string, cur, base stats.Summary, extra []string) error {
	fmt.Fprintln(w, title)
	if cur.Days == 0 {
		_, err := fmt.Fprintln(w, "\nЗаписей нет.")
		return err
	}
	if base.Days > 0 {
		fmt.Fprintf(w, "Для сравнения: %s\n", baseRange)
	}
	fmt.Fprintln(w)

	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	row := func(cells ...string) {
		if cells[len(cells)-1] == "" {
			cells = cells[:len(cells)-1]
		}
		fmt.Fprintf(tw, "  %s\n", strings.Join(cells, "\t"))
	}
	row("Тренировки", strconv.Itoa(cur.Days), diff(cur.Days, base.Days, base.Days > 0))
	if cur.Reps > 0 || base.Reps > 0 {
		row("Повторы", strconv.Itoa(cur.Reps), percent(cur.Reps, base.Reps))
	}
	if cur.Volume > 0 || base.Volume > 0 {
		row("Объём", cur.Volume.String(), percent(cur.Volume, base.Volume))
	}
	if cur.Duration > 0 || base.Duration > 0 {
		row("Время", workout.FormatDuration(cur.Duration), percent(cur.Duration, base.Duration))
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	fmt.Fprintln(w, "\nПо упражнениям")
	tw = tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	for _, e := range cur.Exercises {
		cols := []string{e.Name, countOf(e.Days, "тренировка", "тренировки", "тренировок")}
		if e.Reps > 0 {
			cols = append(cols, formatReps(e.Reps))
		}
		if e.Volume > 0 {
			cols = append(cols, "объём "+e.Volume.String())
		}
		if e.Duration > 0 {
			cols = append(cols, workout.FormatDuration(e.Duration))
		}
		fmt.Fprintf(tw, "  %s\n", strings.Join(cols, "\t"))
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	if len(extra) > 0 {
		fmt.Fprintln(w)
		for _, line := range extra {
			fmt.Fprintln(w, line)
		}
	}
	return nil
}

// trendLines draws one sparkline per measure over the periods of series,
// oldest first. Measures that are zero everywhere are left out.
func trendLines(series []stats.Summary, name string) []string {
	lines := []string{"Динамика за " + name + " (новее справа)"}

	pick := func(f func(stats.Summary) int64) []int64 {
		v := make([]int64, len(series))
		for i, s := range series {
			v[i] = f(s)
		}
		return v
	}
	rows := []struct {
		label  string
		values []int64
	}{
		{"Тренировки", pick(func(s stats.Summary) int64 { return int64(s.Days) })},
		{"Повторы", pick(func(s stats.Summary) int64 { return int64(s.Reps) })},
		{"Объём", pick(func(s stats.Summary) int64 { return int64(s.Volume) })},
		{"Время", pick(func(s stats.Summary) int64 { return int64(s.Duration) })},
	}
	for _, r := range rows {
		if slices.Max(r.values) > 0 {
			lines = append(lines, fmt.Sprintf("  %-13s%s", r.label, stats.Sparkline(r.values)))
		}
	}
	return lines
}

// percent renders the change from prev to cur: "+8%", "−5%", "0%".
// It is empty when there is nothing to compare with.
func percent[T ~int | ~int64](cur, prev T) string {
	p, ok := stats.Change(cur, prev)
	if !ok {
		return ""
	}
	return signed(p) + "%"
}

// diff renders an absolute change: "+1", "−2", "0".
func diff(cur, prev int, ok bool) string {
	if !ok {
		return ""
	}
	return signed(cur - prev)
}

// signed formats n with an explicit sign, using a true minus.
func signed(n int) string {
	switch {
	case n > 0:
		return "+" + strconv.Itoa(n)
	case n < 0:
		return "−" + strconv.Itoa(-n)
	default:
		return "0"
	}
}

// formatRange renders a period compactly: "14–20 декабря",
// "28 ноября – 4 декабря", "29 декабря 2025 – 4 января 2026".
func formatRange(p stats.Period, today workout.Date) string {
	from, to := p.From, p.To
	switch {
	case from == to:
		return dayMonth(from, today)
	case from.Year == to.Year && from.Month == to.Month:
		return strconv.Itoa(from.Day) + "–" + dayMonth(to, today)
	case from.Year == to.Year:
		return dayMonth(from, workout.Date{Year: from.Year}) + " – " + dayMonth(to, today)
	default:
		return dayMonth(from, workout.Date{}) + " – " + dayMonth(to, workout.Date{})
	}
}
