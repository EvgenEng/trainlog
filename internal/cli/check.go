package cli

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <упражнение> [вес] <подходы>",
		Short: "Проверить запись, ничего не сохраняя",
		Long: `Показывает, как trainlog поймёт запись. Полезно, чтобы освоить формат.

Подходы: 5x20 (5 по 20), 20+18+15 (разные), 20 (один подход).
Время:   3x60s, 90с, 1m30s, 2мин.
Вес в килограммах, указывается перед подходами: 16, 16кг, 16,5.
Без веса упражнение считается с собственным весом.`,
		Example: `  trainlog check махи 16 5x20
  trainlog check гоблет присед 16 4x12
  trainlog check отжимания 20+18+15
  trainlog check планка 3x60s`,
		RunE: func(cmd *cobra.Command, args []string) error {
			e, err := workout.Parse(args)
			if err != nil {
				return err
			}
			return printEntry(cmd.OutOrStdout(), e)
		},
	}
}

func printEntry(w io.Writer, e workout.Entry) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	row := func(label string, value any) { fmt.Fprintf(tw, "%s:\t%v\n", label, value) }

	row("Упражнение", e.Exercise)
	if e.Weight > 0 {
		row("Вес", e.Weight)
	} else {
		row("Вес", "собственный")
	}
	row("Подходы", e.FormatSets())

	if e.Timed() {
		row("Время", workout.FormatDuration(e.TotalDuration()))
	} else {
		row("Повторы", e.TotalReps())
		if v := e.Volume(); v > 0 {
			row("Объём", v)
		}
	}

	return tw.Flush()
}
