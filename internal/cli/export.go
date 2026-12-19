package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/export"
	"github.com/EvgenEng/trainlog/internal/workout"
)

func newExportCmd(s *session) *cobra.Command {
	var (
		output, from, to string
		perSet, standard bool
	)

	cmd := &cobra.Command{
		Use:   "export",
		Short: "Выгрузить дневник в CSV для Excel или Google Таблиц",
		Long: `Сохраняет записи в CSV-файл. По умолчанию файл рассчитан на Excel
с русскими настройками: разделитель «;», дробная часть через запятую.
Флаг --standard даёт обычный CSV с запятыми для скриптов и других программ.`,
		Example: `  trainlog export
  trainlog export -o december.csv --from 01.12 --to 31.12
  trainlog export --per-set --standard -o sets.csv
  trainlog export -o -`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			today := s.today()
			start, end := workout.Date{Year: 1, Month: 1, Day: 1}, today
			var err error
			if from != "" {
				if start, err = parseDay(from, today); err != nil {
					return err
				}
			}
			if to != "" {
				if end, err = parseDay(to, today); err != nil {
					return err
				}
			}
			if start.Compare(end) > 0 {
				return errors.New("--from позже, чем --to")
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			records, err := store.Entries(cmd.Context(), start, end)
			if err != nil {
				return err
			}

			opts := export.Options{Dialect: export.Excel, PerSet: perSet}
			if standard {
				opts.Dialect = export.Standard
			}

			if output == "-" {
				_, err := export.WriteCSV(cmd.OutOrStdout(), dated(records), opts)
				return err
			}
			if output == "" {
				output = "trainlog-" + today.String() + ".csv"
			}

			var rows int
			err = writeFileAtomic(output, func(w io.Writer) error {
				rows, err = export.WriteCSV(w, dated(records), opts)
				return err
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Выгружено %s в %s\n",
				countOf(rows, "строка", "строки", "строк"), output)
			return err
		},
	}

	f := cmd.Flags()
	f.VarP(namedString{&output, "file"}, "output", "o", "куда сохранить; «-» — вывести в терминал (по умолчанию trainlog-<дата>.csv)")
	f.Var(namedString{&from, "date"}, "from", "начало периода: 01.12, 2026-12-01 (по умолчанию с первой записи)")
	f.Var(namedString{&to, "date"}, "to", "конец периода (по умолчанию сегодня)")
	f.BoolVar(&perSet, "per-set", false, "по строке на каждый подход, а не на упражнение")
	f.BoolVar(&standard, "standard", false, "обычный CSV: запятые и точка в дробях")

	return cmd
}

// writeFileAtomic writes to a temporary file next to path and renames it
// into place, so an interrupted export never leaves a truncated file.
func writeFileAtomic(path string, write func(io.Writer) error) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".trainlog-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать файл рядом с %s: %w", path, err)
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()

	if err = write(f); err != nil {
		return err
	}
	// CreateTemp makes owner-only files; an export is an ordinary document.
	if err = f.Chmod(0o644); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("не удалось сохранить %s (может быть, файл открыт в Excel?): %w", path, err)
	}
	return nil
}
