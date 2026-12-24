package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/stats"
	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

func newTodayCmd(s *session) *cobra.Command {
	var (
		day string
		ids bool
	)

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
			var streak string
			if date == today {
				if streak, err = currentStreak(cmd.Context(), store, today); err != nil {
					return err
				}
				if s.hintsOn() {
					recent, err := recent(cmd.Context(), store, today)
					if err != nil {
						return err
					}
					if hint := recoveryHint(recent, today); len(hint) > 0 {
						if streak != "" {
							streak += "\n"
						}
						streak += "\n" + strings.Join(hint, "\n")
					}
				}
			}
			return printDay(cmd.OutOrStdout(), date, today, records, ids, streak)
		},
	}
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "показать другой день: вчера, 18.12, 2026-12-18")
	cmd.Flags().BoolVar(&ids, "ids", false, "показать номера записей для edit и delete")

	return cmd
}

// currentStreak renders the run of training days that ends today.
func currentStreak(ctx context.Context, store *storage.Store, today workout.Date) (string, error) {
	days, err := store.Days(ctx)
	if err != nil {
		return "", err
	}
	return streakLine(stats.Streaks(days, today)), nil
}

// printDay prints one day. A non-empty streak is added as a last line.
func printDay(w io.Writer, date, today workout.Date, records []storage.Record, ids bool, streak string) error {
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
		if _, err := fmt.Fprintf(w, "%s записей нет.\nДобавить: trainlog add махи 16 5x20\n", when); err != nil {
			return err
		}
		return writeLine(w, streak)
	}

	fmt.Fprintf(w, "%s\n\n", dayTitle(date, today))
	if err := writeEntries(w, records, ids); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "\nИтого: %s\n", summarize(records)); err != nil {
		return err
	}
	return writeLine(w, streak)
}

// writeLine prints s and a line break, or nothing if s is empty.
func writeLine(w io.Writer, s string) error {
	if s == "" {
		return nil
	}
	_, err := fmt.Fprintln(w, s)
	return err
}

// writeEntries prints records as an aligned table, one entry per line,
// optionally prefixed with entry numbers.
func writeEntries(w io.Writer, records []storage.Record, ids bool) error {
	// The table is laid out first, and the notes are put under their rows
	// afterwards: a line without tabs in the middle would break the columns.
	var table bytes.Buffer
	tw := tabwriter.NewWriter(&table, 0, 0, 3, ' ', 0)
	for _, r := range records {
		weight := ""
		if r.Weight > 0 {
			weight = r.Weight.String()
		}
		id := ""
		if ids {
			id = "#" + strconv.FormatInt(r.ID, 10) + "\t"
		}
		fmt.Fprintf(tw, "  %s%s\t%s\t%s\t%s\n", id, r.Exercise, weight, r.FormatSets(), strings.Join(totals(r.Entry), "\t"))
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	lines := strings.SplitAfter(table.String(), "\n")
	for i, r := range records {
		if _, err := io.WriteString(w, lines[i]); err != nil {
			return err
		}
		if r.Light {
			if _, err := io.WriteString(w, "    ↳ лёгкая\n"); err != nil {
				return err
			}
		}
		if r.Note != "" {
			if _, err := fmt.Fprintf(w, "    ↳ %s\n", r.Note); err != nil {
				return err
			}
		}
	}
	return nil
}

// summarize totals records: "3 упражнения, 148 повторов, объём 2368 кг".
func summarize(records []storage.Record) string {
	var (
		reps      int
		volume    workout.Weight
		duration  time.Duration
		exercises = make(map[string]struct{})
	)
	for _, r := range records {
		reps += r.TotalReps()
		volume += r.Volume()
		duration += r.TotalDuration()
		exercises[workout.ExerciseKey(r.Exercise)] = struct{}{}
	}

	parts := []string{countOf(len(exercises), "упражнение", "упражнения", "упражнений")}
	if reps > 0 {
		parts = append(parts, formatReps(reps))
	}
	if volume > 0 {
		parts = append(parts, "объём "+volume.String())
	}
	if duration > 0 {
		parts = append(parts, "время "+workout.FormatDuration(duration))
	}
	return strings.Join(parts, ", ")
}
