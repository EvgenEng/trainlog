package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

const idsHint = "номера записей показывает trainlog log --ids"

// parseID accepts an entry number as shown by --ids: "42" or "#42".
func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimPrefix(s, "#"), 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("%q — не номер записи; %s", s, idsHint)
	}
	return id, nil
}

func entryNotFound(id int64) error {
	return fmt.Errorf("записи #%d нет; %s", id, idsHint)
}

// describe renders a record with its number and day:
// "#42, 18 декабря: махи, 16 кг, 5×20 — 100 повторов, объём 1600 кг".
func describe(r storage.Record, today workout.Date) string {
	return fmt.Sprintf("#%d, %s: %s", r.ID, relativeDay(r.Date, today), summary(r.Entry))
}

func newDeleteCmd(s *session) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:     "delete <номер>...",
		Aliases: []string{"del"},
		Short:   "Удалить записи по номерам",
		Long: `Удаляет записи с указанными номерами. Номера показывает
trainlog log --ids или trainlog today --ids. Перед удалением спрашивает подтверждение.`,
		Example: `  trainlog delete 42
  trainlog delete 42 43 --yes`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("укажите номер записи; " + idsHint)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ids := make([]int64, 0, len(args))
			seen := make(map[int64]bool)
			for _, a := range args {
				id, err := parseID(a)
				if err != nil {
					return err
				}
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			// Check every number before touching anything, so a typo in the
			// third number does not leave the first two deleted.
			today := s.today()
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, plural(len(ids), "Будет удалена:", "Будут удалены:", "Будут удалены:"))
			for _, id := range ids {
				r, err := store.Get(cmd.Context(), id)
				if errors.Is(err, storage.ErrNotFound) {
					return entryNotFound(id)
				}
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "  %s\n", describe(r, today))
			}

			if !yes {
				ok, err := confirm(cmd.InOrStdin(), out, "Удалить? [д/Н] ")
				if err != nil {
					return err
				}
				if !ok {
					_, err := fmt.Fprintln(out, "Отменено, ничего не удалено.")
					return err
				}
			}

			for _, id := range ids {
				if _, err := store.Delete(cmd.Context(), id); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(out, "Удалено: %s\n", countOf(len(ids), "запись", "записи", "записей"))
			return err
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "не спрашивать подтверждение")

	return cmd
}

// confirm asks a yes/no question and reads the answer. Anything other than
// an explicit yes, including end of input, means no.
func confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	if _, err := fmt.Fprint(out, question); err != nil {
		return false, err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	if errors.Is(err, io.EOF) && line == "" {
		fmt.Fprintln(out)
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "д", "да", "y", "yes":
		return true, nil
	}
	return false, nil
}

func newEditCmd(s *session) *cobra.Command {
	var day, note string
	var light bool

	cmd := &cobra.Command{
		Use:   "edit <номер> [<упражнение> [вес] <подходы>]",
		Short: "Исправить запись или её дату",
		Long: `Заменяет содержимое записи с указанным номером. Можно поменять только день,
только запись, только заметку или всё сразу. Заметка остаётся прежней, пока вы
не укажете --note; пустая заметка (--note "") её убирает.
Номера показывает trainlog log --ids.`,
		Example: `  trainlog edit 42 махи 16 5x15
  trainlog edit 42 --date вчера
  trainlog edit 42 махи 16 5x15 --date 18.12
  trainlog edit 42 --note "техника хромала"
  trainlog edit 42 --note ""`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("укажите номер записи; " + idsHint)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			noteGiven := cmd.Flags().Changed("note")
			if len(args) == 1 && day == "" && !noteGiven && !cmd.Flags().Changed("light") {
				return errors.New("укажите новую запись, --date, --note, --light или всё сразу")
			}

			var e workout.Entry
			if len(args) > 1 {
				if e, err = workout.Parse(args[1:]); err != nil {
					return err
				}
			}
			today := s.today()
			var date workout.Date
			if day != "" {
				if date, err = parseDay(day, today); err != nil {
					return err
				}
				if date.Compare(today) > 0 {
					return errors.New("нельзя перенести тренировку на будущую дату")
				}
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			old, err := store.Get(cmd.Context(), id)
			if errors.Is(err, storage.ErrNotFound) {
				return entryNotFound(id)
			}
			if err != nil {
				return err
			}
			if len(args) == 1 {
				e = old.Entry
			}
			e.Note = old.Note
			e.Light = old.Light
			if cmd.Flags().Changed("light") {
				e.Light = light
			}
			if noteGiven {
				if e.Note, err = workout.CleanNote(note); err != nil {
					return err
				}
			}
			if day == "" {
				date = old.Date
			}

			before, after, err := store.Update(cmd.Context(), id, date, e)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Было:  %s\nСтало: %s\n", describe(before, today), describe(after, today))
			return err
		},
	}
	cmd.Flags().VarP(namedString{&day, "date"}, "date", "d", "новый день тренировки: вчера, 18.12, 2026-12-18")
	cmd.Flags().VarP(namedString{&note, "text"}, "note", "m", "новая заметка; пустая убирает заметку")
	cmd.Flags().BoolVar(&light, "light", false, "отметить запись как лёгкую (--light=false снимает отметку)")

	return cmd
}

func newBackupCmd(s *session) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Сохранить резервную копию дневника",
		Long: `Сохраняет полную копию базы в один файл. Копия согласованная: её можно делать
в любой момент. По умолчанию файлы складываются в папку backups рядом с базой.
Надёжнее хранить копию на другом диске или в облачной папке: укажите путь через -o.

Восстановление: закройте trainlog и скопируйте файл копии на место основной базы
под именем trainlog.db, удалив рядом trainlog.db-wal и trainlog.db-shm, если они есть.`,
		Example: `  trainlog backup
  trainlog backup -o D:\Backup\trainlog.db`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			db, err := s.dbFile()
			if err != nil {
				return err
			}
			path := output
			if path == "" {
				path = filepath.Join(filepath.Dir(db), "backups", storage.BackupName(s.now()))
			}

			store, err := s.openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer store.Close()

			err = store.Backup(cmd.Context(), path)
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("файл %s уже существует; укажите другое имя через -o", path)
			}
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Резервная копия сохранена: %s\n", path)
			return err
		},
	}
	cmd.Flags().VarP(namedString{&output, "file"}, "output", "o", "куда сохранить (по умолчанию папка backups рядом с базой)")

	return cmd
}

// completeExercises suggests known exercise names while typing an argument.
func completeExercises(s *session, maxArgs int) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) >= maxArgs {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		store, err := s.openStore(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		defer store.Close()

		names, err := store.ExerciseNames(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

func localizeCompletion(c *cobra.Command) {
	c.Short = "Автодополнение команд по Tab"
	c.Long = `Печатает скрипт автодополнения для оболочки. После его подключения
Tab подставляет команды, флаги и названия ваших упражнений.`

	shells := map[string]string{
		"powershell": "Скрипт для PowerShell",
		"bash":       "Скрипт для bash",
		"zsh":        "Скрипт для zsh",
		"fish":       "Скрипт для fish",
	}
	for _, sub := range c.Commands() {
		if short, ok := shells[sub.Name()]; ok {
			sub.Short = short
			sub.Long = ""
		}
		if f := sub.Flags().Lookup("no-descriptions"); f != nil {
			f.Usage = "без описаний у вариантов"
		}
		if sub.Name() == "powershell" {
			sub.Long = `Подключить в текущем окне:

  trainlog completion powershell | Out-String | Invoke-Expression

Подключать автоматически в каждом новом окне: откройте профиль командой
notepad $PROFILE (если файла нет, создайте его: New-Item -Type File -Force $PROFILE),
добавьте строку выше и сохраните.`
		}
	}
}
