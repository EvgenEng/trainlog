package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

func newExercisesCmd(s *session) *cobra.Command {
	return &cobra.Command{
		Use:     "exercises",
		Aliases: []string{"ex"},
		Short:   "Список упражнений",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			list, err := store.Exercises(cmd.Context())
			if err != nil {
				return err
			}
			return printExercises(cmd.OutOrStdout(), list, s.today())
		},
	}
}

func printExercises(w io.Writer, list []storage.Exercise, today workout.Date) error {
	if len(list) == 0 {
		_, err := fmt.Fprintln(w, "Упражнений пока нет. Добавить: trainlog add махи 16 5x20")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	for _, x := range list {
		fmt.Fprintf(tw, "  %s\t%s\tпоследняя: %s\n",
			x.Name, countOf(x.Days, "тренировка", "тренировки", "тренировок"), relativeDay(x.Last, today))
	}
	return tw.Flush()
}

func relativeDay(d, today workout.Date) string {
	switch d {
	case today:
		return "сегодня"
	case today.AddDays(-1):
		return "вчера"
	default:
		return dayMonth(d, today)
	}
}

func newRecordsCmd(s *session) *cobra.Command {
	return &cobra.Command{
		Use:     "records [упражнение]",
		Aliases: []string{"r"},
		Short:   "Личные рекорды",
		Example: `  trainlog records
  trainlog records махи`,
		ValidArgsFunction: completeExercises(s, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			all, err := store.AllEntries(cmd.Context())
			if err != nil {
				return err
			}
			items := dated(all)
			records := stats.PersonalRecords(items)

			if len(args) > 0 {
				name := strings.Join(args, " ")
				if records, err = filterRecords(records, name); err != nil {
					return err
				}
			}
			return printRecords(cmd.OutOrStdout(), records, s.today(), recordTrends(items, s.today()))
		},
	}
}

func filterRecords(records []stats.Records, name string) ([]stats.Records, error) {
	names := make([]string, len(records))
	for i, r := range records {
		if workout.ExerciseKey(r.Name) == workout.ExerciseKey(name) {
			return records[i : i+1], nil
		}
		names[i] = r.Name
	}
	return nil, notFound(name, names)
}

// recordTrendWeeks is how many weeks the sparkline of an exercise covers.
const recordTrendWeeks = 8

// recordTrends draws, for each exercise, the weekly work of the last weeks:
// repetitions, or time under load for timed exercises. An exercise that was
// trained in fewer than two of those weeks has no trend. The map is keyed by
// workout.ExerciseKey.
func recordTrends(items []workout.Dated, today workout.Date) map[string]string {
	before := func(p stats.Period) stats.Period { return stats.Week(p.From.AddDays(-1)) }
	series := stats.Series(items, stats.Week(today), recordTrendWeeks, before)

	type weekly struct {
		values []int64
		active int
	}
	byKey := make(map[string]*weekly)
	for i, week := range series {
		for _, e := range week.Exercises {
			key := workout.ExerciseKey(e.Name)
			w := byKey[key]
			if w == nil {
				w = &weekly{values: make([]int64, len(series))}
				byKey[key] = w
			}
			w.values[i] = int64(e.Reps)
			if e.Reps == 0 {
				w.values[i] = int64(e.Duration)
			}
			w.active++
		}
	}

	trends := make(map[string]string)
	for key, w := range byKey {
		if w.active >= 2 {
			trends[key] = stats.Sparkline(w.values)
		}
	}
	return trends
}

func printRecords(w io.Writer, records []stats.Records, today workout.Date, trends map[string]string) error {
	if len(records) == 0 {
		_, err := fmt.Fprintln(w, "Записей пока нет. Добавить: trainlog add махи 16 5x20")
		return err
	}

	for i, r := range records {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s · %s\n", r.Name, countOf(r.Days, "тренировка", "тренировки", "тренировок"))

		tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
		line := func(label, value string, d workout.Date) {
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", label, value, relativeDay(d, today))
		}
		if r.SetReps.Set() {
			line("Подход", formatReps(r.SetReps.Value), r.SetReps.Date)
			line("Тренировка", formatReps(r.DayReps.Value), r.DayReps.Date)
		}
		if r.SetDuration.Set() {
			line("Подход", workout.FormatDuration(r.SetDuration.Value), r.SetDuration.Date)
			line("Тренировка", workout.FormatDuration(r.DayDuration.Value), r.DayDuration.Date)
		}
		if r.Weight.Set() {
			line("Вес", r.Weight.Value.String(), r.Weight.Date)
		}
		if r.DayVolume.Set() {
			line("Объём за тренировку", r.DayVolume.Value.String(), r.DayVolume.Date)
		}
		if trend := trends[workout.ExerciseKey(r.Name)]; trend != "" {
			what := "повторы"
			if !r.SetReps.Set() {
				what = "время"
			}
			fmt.Fprintf(tw, "  Динамика\t%s\t%s по неделям, %s\n", trend, what, countOf(recordTrendWeeks, "неделя", "недели", "недель"))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	return nil
}

func newRenameCmd(s *session) *cobra.Command {
	return &cobra.Command{
		Use:   `rename <старое> <новое>`,
		Short: "Переименовать упражнение или объединить два в одно",
		Long: `Переименовывает упражнение во всех записях. Если новое название уже занято
другим упражнением, записи переносятся в него, и два упражнения становятся одним.

Названия из нескольких слов берите в кавычки.`,
		Example: `  trainlog rename свинг махи
  trainlog rename "гоблет присед" "присед с гирей"`,
		ValidArgsFunction: completeExercises(s, 2),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New(`нужно два названия: старое и новое; названия из нескольких слов берите в кавычки, например: trainlog rename "гоблет присед" "присед с гирей"`)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			res, err := store.RenameExercise(cmd.Context(), args[0], args[1])
			if errors.Is(err, storage.ErrNotFound) {
				names, nerr := store.ExerciseNames(cmd.Context())
				if nerr != nil {
					return nerr
				}
				return notFound(args[0], names)
			}
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if res.Merged {
				_, err = fmt.Fprintf(out, "Объединено: %s → %s, перенесено %s\n",
					res.From, res.To, countOf(int(res.Moved), "запись", "записи", "записей"))
			} else {
				_, err = fmt.Fprintf(out, "Переименовано: %s → %s\n", res.From, res.To)
			}
			return err
		},
	}
}

// notFound builds an error for an unknown exercise, suggesting a close match.
func notFound(name string, known []string) error {
	msg := fmt.Sprintf("упражнение «%s» не найдено", name)
	if guess, ok := workout.Closest(name, known); ok {
		msg += fmt.Sprintf("; может быть, «%s»?", guess)
	}
	return errors.New(msg)
}

// typoHint returns a hint for a newly created exercise that looks like a
// misspelling of a known one, or an empty string.
func typoHint(name string, known []string) string {
	key := workout.ExerciseKey(name)
	for _, k := range known {
		if workout.ExerciseKey(k) == key {
			return ""
		}
	}
	guess, ok := workout.Closest(name, known)
	if !ok {
		return ""
	}
	return fmt.Sprintf("Новое упражнение «%s» похоже на «%s». Если это опечатка: trainlog rename %q %q",
		name, guess, name, guess)
}
