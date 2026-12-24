package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/timer"
	"github.com/EvgenEng/trainlog/internal/workout"
)

func newAddCmd(s *session) *cobra.Command {
	var day, note, rest string
	var silent, light bool

	cmd := &cobra.Command{
		Use:     "add <упражнение> [вес] <подходы>",
		Aliases: []string{"a"},
		Short:   "Записать упражнение",
		Long: `Записывает упражнение в дневник. Формат тот же, что у check:
подходы 5x20, 20+18+15 или 20; время 3x60s; вес перед подходами.

С --rest после записи сразу запускается таймер отдыха (Ctrl+C его останавливает,
запись при этом остаётся).

С --light запись считается лёгкой: она продлевает серию дней, но не нагрузка.
После тяжёлого дня или трёх дней с нагрузкой подряд программа напоминает про
лёгкий день; TRAINLOG_HINTS=off выключает напоминания.`,
		Example: `  trainlog add махи 16 5x20
  trainlog add отжимания 20+18+15
  trainlog add планка 3x60s --date вчера
  trainlog add махи 16 5x20 --note "тяжело, плохо спал"
  trainlog add махи 16 5x20 --rest 90s
  trainlog add растяжка 20мин --light`,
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
			e.Light = light
			// Check the rest before recording, so that a typo in it does not
			// leave the entry saved and the command failed.
			var restLength time.Duration
			if rest != "" {
				if restLength, err = timer.ParseLength(rest); err != nil {
					return fmt.Errorf("--rest: %w", err)
				}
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
			if rec.Light {
				prefix += " (лёгкая)"
			}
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
				if _, err := fmt.Fprintln(out, hint); err != nil {
					return err
				}
			}
			lines, err := s.afterAdd(cmd.Context(), store, today, rec)
			if err != nil {
				return err
			}
			for _, line := range lines {
				if _, err := fmt.Fprintln(out, line); err != nil {
					return err
				}
			}
			if restLength > 0 {
				return s.countdown(cmd.Context(), out, timer.Rest(restLength), !silent)
			}
			return nil
		},
	}
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "день тренировки: вчера, 18.12, 2026-12-18 (по умолчанию сегодня)")

	cmd.Flags().VarP(namedString{&note, "text"}, "note", "m", "заметка к записи, до 200 символов: \"тяжело, плохо спал\"")

	cmd.Flags().Var(namedString{&rest, "время"}, "rest", "запустить таймер отдыха после записи: 90s, 1:30")
	cmd.Flags().BoolVar(&light, "light", false, "лёгкая запись (растяжка, прогулка): серию продлевает, нагрузкой не считается")
	cmd.Flags().BoolVar(&silent, "silent", false, "таймер без звукового сигнала")

	return cmd
}
