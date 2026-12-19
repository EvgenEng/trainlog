package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

const maxLogDays = 3660

func newLogCmd(s *session) *cobra.Command {
	var (
		days int
		ids  bool
	)

	cmd := &cobra.Command{
		Use:     "log",
		Aliases: []string{"l"},
		Short:   "Показать тренировки за последние дни",
		Example: `  trainlog log
  trainlog log --days 30`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if days < 1 || days > maxLogDays {
				return fmt.Errorf("--days: от 1 до %d", maxLogDays)
			}
			today := s.today()

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			records, err := store.Entries(cmd.Context(), today.AddDays(1-days), today)
			if err != nil {
				return err
			}
			return printLog(cmd.OutOrStdout(), days, today, records, ids)
		},
	}
	cmd.Flags().IntVarP(&days, "days", "n", 7, "за сколько последних дней показать, включая сегодня")
	cmd.Flags().BoolVar(&ids, "ids", false, "показать номера записей для edit и delete")

	return cmd
}

// printLog prints records day by day, oldest first, so the latest day ends
// up next to the prompt. records must be sorted by date.
func printLog(w io.Writer, days int, today workout.Date, records []storage.Record, ids bool) error {
	period := "За " + countOf(days, "день", "дня", "дней")
	if len(records) == 0 {
		_, err := fmt.Fprintf(w, "%s записей нет.\n", period)
		return err
	}

	groups := groupByDate(records)
	for _, g := range groups {
		fmt.Fprintln(w, dayTitle(g[0].Date, today))
		if err := writeEntries(w, g, ids); err != nil {
			return err
		}
		fmt.Fprintf(w, "  Итого: %s\n\n", summarize(g))
	}

	trainings := countOf(len(groups), "тренировка", "тренировки", "тренировок")
	_, err := fmt.Fprintf(w, "%s: %s, %s\n", period, trainings, summarize(records))
	return err
}

// groupByDate splits date-sorted records into one slice per day.
func groupByDate(records []storage.Record) [][]storage.Record {
	var groups [][]storage.Record
	start := 0
	for i := 1; i <= len(records); i++ {
		if i == len(records) || records[i].Date != records[start].Date {
			groups = append(groups, records[start:i])
			start = i
		}
	}
	return groups
}
