package cli

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

// hintsEnv switches the hints about recovery off when it is "off".
const hintsEnv = "TRAINLOG_HINTS"

// lookback is how many days before today the hints and goals read.
const lookback = 60

const progressWidth = 12

func (s *session) hintsOn() bool {
	switch strings.ToLower(s.getenv(hintsEnv)) {
	case "off", "0", "no", "false", "нет":
		return false
	}
	return true
}

// recent returns the entries of the last two months up to today.
func recent(ctx context.Context, store *storage.Store, today workout.Date) ([]storage.Record, error) {
	return store.Entries(ctx, today.AddDays(-lookback), today)
}

// recoveryHint is the advice about a light day, as lines to print; it is
// empty when there is nothing to advise.
func recoveryHint(records []storage.Record, today workout.Date) []string {
	r := stats.Recover(stats.Loads(dated(records)), today)
	if r.Advice == stats.AdviceNone {
		return nil
	}

	var reason string
	switch {
	case r.Heavy && r.ByVolume:
		reason = fmt.Sprintf("объём %s при обычных %s", workout.Weight(r.Score), workout.Weight(r.Usual))
	case r.Heavy:
		reason = fmt.Sprintf("%s при обычных %d", formatReps(int(r.Score)), r.Usual)
	}

	switch r.Advice {
	case stats.AdviceLightTomorrow:
		first := fmt.Sprintf("Это %d-й день с нагрузкой подряд.", r.Run)
		if r.Heavy {
			first = "Тяжёлый день: " + reason + "."
		}
		return []string{
			first,
			"Завтра лучше лёгкая нагрузка или отдых. Запись с --light серию не прерывает.",
		}
	case stats.AdviceLightToday:
		first := fmt.Sprintf("Вчера был %d-й день с нагрузкой подряд.", r.Run)
		if r.Heavy {
			first = "Вчера был тяжёлый день: " + reason + "."
		}
		return []string{
			first,
			"Сегодня лучше лёгкая нагрузка или отдых: прогулка, растяжка, махи с малым весом.",
			"Записать лёгкую: trainlog add растяжка 20мин --light",
		}
	case stats.AdviceNone:
	}
	return nil
}

// afterAdd tells how a new entry moved the weekly goals and, for today's
// entries, whether a lighter day is due. The lines go after the record.
func (s *session) afterAdd(ctx context.Context, store *storage.Store, today workout.Date, rec storage.Record) ([]string, error) {
	goals, err := store.Goals(ctx)
	if err != nil {
		return nil, err
	}
	// A light entry is what the advice asks for, so it gets none.
	hints := rec.Date == today && !rec.Light && s.hintsOn()
	if len(goals) == 0 && !hints {
		return nil, nil
	}
	records, err := recent(ctx, store, today)
	if err != nil {
		return nil, err
	}

	var lines []string
	if week := stats.Week(today); week.Contains(rec.Date) {
		lines = append(lines, goalLines(goals, records, rec, week)...)
	}
	if hints {
		lines = append(lines, recoveryHint(records, today)...)
	}
	return lines, nil
}

// goalLines reports on the goals that the entry rec moved: the one of its
// exercise and the one of training days.
func goalLines(goals []workout.Goal, records []storage.Record, rec storage.Record, week stats.Period) []string {
	var loadedToday int
	for _, r := range records {
		if r.Date == rec.Date && !r.Light {
			loadedToday++
		}
	}

	var lines []string
	for _, p := range stats.WeekProgress(goals, dated(records), week) {
		switch {
		case p.Kind == workout.GoalDays:
			// Only the entry that makes the day a training day moves this goal.
			if rec.Light || loadedToday != 1 {
				continue
			}
			line := "Тренировочных дней на неделе: " + goalDone(p.Goal, p.Done) + " из " + goalTarget(p.Goal)
			if p.Done == p.Target {
				line += " — цель недели выполнена"
			}
			lines = append(lines, line)
		case stats.Contribution(p.Goal, rec.Entry) > 0:
			before := p.Done - stats.Contribution(p.Goal, rec.Entry)
			head := "Цель недели"
			if before < p.Target && p.Reached() {
				head = "Цель недели выполнена"
			}
			lines = append(lines, fmt.Sprintf("%s: %s — %s из %s (%d%%)",
				head, p.Exercise, goalDone(p.Goal, p.Done), goalTarget(p.Goal), p.Percent()))
		}
	}
	return lines
}

// goalName is how a goal is called in a table.
func goalName(g workout.Goal) string {
	if g.Kind == workout.GoalDays {
		return "Тренировочных дней"
	}
	return g.Exercise
}

// goalDone renders the progress of a goal without its unit: "640", "1600", "4 мин".
func goalDone(g workout.Goal, done int64) string {
	switch g.Kind {
	case workout.GoalVolume:
		return workout.Weight(done).Format(",")
	case workout.GoalTime:
		if done == 0 {
			return "0"
		}
		return workout.FormatDuration(time.Duration(done) * time.Second)
	case workout.GoalReps, workout.GoalDays:
	}
	return strconv.FormatInt(done, 10)
}

// goalTarget renders the size of a goal with its unit, as it follows "из":
// "1000 повторов", "2000 кг", "10 мин", "4 дней".
func goalTarget(g workout.Goal) string {
	switch g.Kind {
	case workout.GoalVolume:
		return workout.Weight(g.Target).String()
	case workout.GoalTime:
		return workout.FormatDuration(time.Duration(g.Target) * time.Second)
	case workout.GoalDays:
		return strconv.FormatInt(g.Target, 10) + " " + genitive(g.Target, "дня", "дней")
	case workout.GoalReps:
	}
	return strconv.FormatInt(g.Target, 10) + " " + genitive(g.Target, "повтора", "повторов")
}

// genitive picks the form of a noun after a number in the genitive: "из 1
// повтора", "из 5 повторов".
func genitive(n int64, one, many string) string {
	if n%10 == 1 && n%100 != 11 {
		return one
	}
	return many
}

// goalSize renders the size of a goal as a noun phrase: "1000 повторов".
func goalSize(g workout.Goal) string {
	switch g.Kind {
	case workout.GoalReps:
		return formatReps(int(g.Target))
	case workout.GoalDays:
		return countOf(int(g.Target), "день", "дня", "дней")
	case workout.GoalVolume, workout.GoalTime:
	}
	return goalAmount(g, g.Target)
}

// goalAmount renders an amount of a goal's unit: "360", "360 кг", "6 мин".
func goalAmount(g workout.Goal, v int64) string {
	switch g.Kind {
	case workout.GoalVolume:
		return workout.Weight(v).String()
	case workout.GoalTime:
		return workout.FormatDuration(time.Duration(v) * time.Second)
	case workout.GoalReps, workout.GoalDays:
	}
	return strconv.FormatInt(v, 10)
}

// progressBar draws how much of target is done, from empty to full.
func progressBar(done, target int64, width int) string {
	if target <= 0 {
		return ""
	}
	n := int(min(max(done, 0), target) * int64(width) / target)
	return strings.Repeat("▓", n) + strings.Repeat("░", width-n)
}

// goalTable renders the progress of goals as an aligned table, one goal per
// line. When the week is under way, each line says what is left per day.
func goalTable(progress []stats.Progress, today workout.Date, week stats.Period) []string {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 3, ' ', 0)
	for _, p := range progress {
		status := ""
		switch {
		case p.Reached():
			status = "✓ выполнено"
		case p.Kind == workout.GoalDays && week.Contains(today):
			status = "ещё " + countOf(int(p.Left()), "день", "дня", "дней")
		case p.Kind == workout.GoalDays:
		default:
			if perDay, ok := p.PerDay(today, week); ok {
				status = fmt.Sprintf("ещё %s, по %s в день", goalAmount(p.Goal, p.Left()), goalAmount(p.Goal, perDay))
			}
		}
		fmt.Fprintf(tw, "  %s\t%s из %s\t%s %d%%\t%s\n", goalName(p.Goal), goalDone(p.Goal, p.Done), goalTarget(p.Goal),
			progressBar(p.Done, p.Target, progressWidth), p.Percent(), status)
	}
	_ = tw.Flush()
	return strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
}
