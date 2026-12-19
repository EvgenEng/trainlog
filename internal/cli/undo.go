package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/storage"
)

func newUndoCmd(s *session) *cobra.Command {
	return &cobra.Command{
		Use:   "undo",
		Short: "Удалить последнюю добавленную запись",
		Long: `Удаляет запись, которая была добавлена последней, независимо от того,
за какой день она сделана. Повторный вызов удалит предыдущую.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			rec, err := store.DeleteLast(cmd.Context())
			if errors.Is(err, storage.ErrNotFound) {
				return errors.New("отменять нечего: в дневнике нет записей")
			}
			if err != nil {
				return err
			}

			prefix := "Удалено"
			if today := s.today(); rec.Date != today {
				prefix += " (" + dayMonth(rec.Date, today) + ")"
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", prefix, summary(rec.Entry))
			return err
		},
	}
}
