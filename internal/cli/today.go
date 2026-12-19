package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

func newTodayCmd(s *session) *cobra.Command {
	var day string

	cmd := &cobra.Command{
		Use:     "today",
		Aliases: []string{"t"},
		Short:   "Показать тренировку за сегодня",
		Example: `  trainlog today
  trainlog today --date вчера`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			today := s.today()
			date, err := parseDay(day, today)
			if err != nil {
				return err
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			records, err := store.Entries(cmd.Context(), date, date)
			if err != nil {
				return err
			}
			return printDay(cmd.OutOrStdout(), date, today, records)
		},
	}
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "показать другой день: вчера, 18.12, 2026-12-18")

	return cmd
}

func printDay(w io.Writer, date, today workout.Date, records []storage.Record) error {
	if len(records) == 0 {
		var when string
		switch date {
		case today:
			when = "Сегодня"
		case today.AddDays(-1):
			when = "Вчера"
		default:
			when = "За " + dayMonth(date, today)
		}
		_, err := fmt.Fprintf(w, "%s записей нет.\nДобавить: trainlog add махи 16 5x20\n", when)
		return err
	}

	fmt.Fprintf(w, "%s\n\n", dayTitle(date, today))

	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	var (
		reps      int
		volume    workout.Weight
		duration  time.Duration
		exercises = make(map[string]struct{})
	)
	for _, r := range records {
		weight := ""
		if r.Weight > 0 {
			weight = r.Weight.String()
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", r.Exercise, weight, r.FormatSets(), strings.Join(totals(r.Entry), "\t"))

		reps += r.TotalReps()
		volume += r.Volume()
		duration += r.TotalDuration()
		exercises[workout.ExerciseKey(r.Exercise)] = struct{}{}
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	total := []string{countOf(len(exercises), "упражнение", "упражнения", "упражнений")}
	if reps > 0 {
		total = append(total, formatReps(reps))
	}
	if volume > 0 {
		total = append(total, "объём "+volume.String())
	}
	if duration > 0 {
		total = append(total, "время "+workout.FormatDuration(duration))
	}
	_, err := fmt.Fprintf(w, "\nИтого: %s\n", strings.Join(total, ", "))
	return err
}
