package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

func newGoalCmd(s *session) *cobra.Command {
	var (
		day  string
		days int
	)

	cmd := &cobra.Command{
		Use:   "goal [упражнение цель]",
		Short: "Цели на неделю: поставить и посмотреть, как идут дела",
		Long: `Без аргументов показывает цели и сколько сделано на этой неделе (с понедельника).

Цель для упражнения: число значит повторы, 2000кг объём, 10мин время.
Цель 0 убирает цель. Цель на число тренировочных дней: --days 4.
Лёгкие записи (--light) идут в цели своих упражнений, но не считаются
тренировочным днём.`,
		Example: `  trainlog goal
  trainlog goal махи 1000
  trainlog goal махи 2000кг
  trainlog goal планка 10мин
  trainlog goal --days 4
  trainlog goal махи 0`,
		RunE: func(cmd *cobra.Command, args []string) error {
			today := s.today()
			daysGiven := cmd.Flags().Changed("days")
			if daysGiven && len(args) > 0 {
				return errors.New("--days ставит цель на число дней, упражнение тут не нужно")
			}
			if len(args) == 1 {
				return errors.New("укажите цель, например: trainlog goal махи 1000")
			}

			date, err := parseDay(day, today)
			if err != nil {
				return err
			}
			if date.Compare(today) > 0 {
				return errors.New("эта неделя ещё не началась")
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			out := cmd.OutOrStdout()
			switch {
			case daysGiven:
				if days < 0 || days > workout.MaxGoalDays {
					return fmt.Errorf("--days: число от 0 до %d", workout.MaxGoalDays)
				}
				goal := workout.Goal{Kind: workout.GoalDays, Target: int64(days)}
				if err := changeGoal(cmd, store, goal, out); err != nil {
					return err
				}
			case len(args) > 1:
				goal, err := parseGoal(cmd, store, args, out)
				if err != nil {
					return err
				}
				if err := changeGoal(cmd, store, goal, out); err != nil {
					return err
				}
			}
			return printGoals(cmd, store, out, date, today, len(args) > 0 || daysGiven)
		},
	}
	cmd.Flags().IntVar(&days, "days", 0, "цель: сколько дней в неделю тренироваться (0 убирает цель)")
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "посмотреть другую неделю: любой её день, 01.12, 2026-12-01")

	return cmd
}

// parseGoal reads "упражнение цель" and settles the spelling of the exercise.
func parseGoal(cmd *cobra.Command, store *storage.Store, args []string, out io.Writer) (workout.Goal, error) {
	name := strings.Join(strings.Fields(strings.Join(args[:len(args)-1], " ")), " ")
	if strings.IndexFunc(name, unicode.IsLetter) < 0 {
		return workout.Goal{}, &workout.ParseError{Token: name, Reason: "в названии упражнения должны быть буквы"}
	}
	kind, target, err := workout.ParseGoalTarget(args[len(args)-1])
	if err != nil {
		return workout.Goal{}, err
	}

	known, err := store.ExerciseNames(cmd.Context())
	if err != nil {
		return workout.Goal{}, err
	}
	for _, k := range known {
		if workout.ExerciseKey(k) == workout.ExerciseKey(name) {
			return workout.Goal{Exercise: k, Kind: kind, Target: target}, nil
		}
	}
	if target > 0 {
		note := fmt.Sprintf("Упражнения «%s» пока нет в дневнике: цель начнёт считаться с первой записи.", name)
		if guess, ok := workout.Closest(name, known); ok {
			note = fmt.Sprintf("Упражнения «%s» пока нет в дневнике, похоже на «%s». Если это опечатка: trainlog goal %q 0 и поставьте цель заново.",
				name, guess, name)
		}
		if _, err := fmt.Fprintln(out, note); err != nil {
			return workout.Goal{}, err
		}
	}
	return workout.Goal{Exercise: name, Kind: kind, Target: target}, nil
}

// changeGoal stores goal, or removes it when its target is zero.
func changeGoal(cmd *cobra.Command, store *storage.Store, goal workout.Goal, out io.Writer) error {
	if goal.Target == 0 {
		err := store.RemoveGoal(cmd.Context(), goal.Exercise)
		if errors.Is(err, storage.ErrNotFound) {
			if goal.Kind == workout.GoalDays {
				return errors.New("цели на число дней нет")
			}
			return fmt.Errorf("цели для «%s» нет", goal.Exercise)
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Цель убрана: %s.\n\n", goalName(goal))
		return err
	}

	if goal.Kind != workout.GoalDays {
		goal.Exercise = strings.TrimSpace(goal.Exercise)
	}
	if err := store.SetGoal(cmd.Context(), goal); err != nil {
		return err
	}
	msg := fmt.Sprintf("%s — %s", goalName(goal), goalSize(goal))
	if goal.Kind == workout.GoalDays {
		msg = "тренироваться " + goalSize(goal)
	}
	_, err := fmt.Fprintf(out, "Цель на неделю: %s.\n\n", msg)
	return err
}

// printGoals shows how the goals stand in the week of date. After a change
// the list may be empty, and then it is not explained how to set a goal.
func printGoals(cmd *cobra.Command, store *storage.Store, out io.Writer, date, today workout.Date, changed bool) error {
	goals, err := store.Goals(cmd.Context())
	if err != nil {
		return err
	}
	if len(goals) == 0 {
		if changed {
			_, err := fmt.Fprintln(out, "Целей на неделю не осталось.")
			return err
		}
		_, err := fmt.Fprint(out, `Целей на неделю нет. Поставить:
  trainlog goal махи 1000        повторы
  trainlog goal махи 2000кг      объём
  trainlog goal планка 10мин     время
  trainlog goal --days 4         дней тренировок
`)
		return err
	}

	week := stats.Week(date)
	records, err := store.Entries(cmd.Context(), week.From, week.To)
	if err != nil {
		return err
	}
	title := "Цели на неделю: " + formatRange(week, today)
	if week.Contains(today) {
		title += fmt.Sprintf(" (идёт %d-й день)", stats.Period{From: week.From, To: today}.Days())
	}
	fmt.Fprintln(out, title)
	fmt.Fprintln(out)
	for _, line := range goalTable(stats.WeekProgress(goals, dated(records), week), today, week) {
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}
