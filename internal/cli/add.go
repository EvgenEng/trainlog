package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/workout"
)

func newAddCmd(s *session) *cobra.Command {
	var day, note string

	cmd := &cobra.Command{
		Use:     "add <упражнение> [вес] <подходы>",
		Aliases: []string{"a"},
		Short:   "Записать упражнение",
		Long: `Записывает упражнение в дневник. Формат тот же, что у check:
подходы 5x20, 20+18+15 или 20; время 3x60s; вес перед подходами.`,
		Example: `  trainlog add махи 16 5x20
  trainlog add отжимания 20+18+15
  trainlog add планка 3x60s --date вчера
  trainlog add махи 16 5x20 --note "тяжело, плохо спал"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			today := s.today()
			date, err := parseDay(day, today)
			if err != nil {
				return err
			}
			if date.Compare(today) > 0 {
				return errors.New("нельзя записать тренировку на будущую дату")
			}

			e, err := workout.Parse(args)
			if err != nil {
				return err
			}
			if e.Note, err = workout.CleanNote(note); err != nil {
				return err
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			known, err := store.ExerciseNames(cmd.Context())
			if err != nil {
				return err
			}
			rec, err := store.Add(cmd.Context(), date, e)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			prefix := "Записано"
			if date != today {
				prefix += " на " + dayMonth(date, today)
			}
			if _, err := fmt.Fprintf(out, "%s: %s\n", prefix, summary(rec.Entry)); err != nil {
				return err
			}
			if rec.Note != "" {
				if _, err := fmt.Fprintf(out, "Заметка: %s\n", rec.Note); err != nil {
					return err
				}
			}
			if hint := typoHint(rec.Exercise, known); hint != "" {
				_, err = fmt.Fprintln(out, hint)
			}
			return err
		},
	}
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "день тренировки: вчера, 18.12, 2026-12-18 (по умолчанию сегодня)")

	cmd.Flags().VarP(namedString{&note, "text"}, "note", "m", "заметка к записи, до 200 символов: \"тяжело, плохо спал\"")

	return cmd
}
