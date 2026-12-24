// Package cli wires trainlog commands to the terminal.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/buildinfo"
	"github.com/EvgenEng/trainlog/internal/storage"
	"github.com/EvgenEng/trainlog/internal/workout"
)

const dbEnv = "TRAINLOG_DB"

// app carries what commands need from the outside world, so tests can
// substitute the clock and the environment.
type app struct {
	now    func() time.Time
	getenv func(string) string
	// tick is how often a running timer redraws itself; zero means the
	// default. Tests make it short.
	tick time.Duration
}

// session holds the state of one command-line invocation, such as global
// flag values. It is created per run so that nothing leaks between runs.
type session struct {
	*app
	dbPath string
}

// Run executes the command line described by args and returns the process
// exit code. It never calls os.Exit, so it can be driven from tests.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return run(ctx, &app{now: time.Now, getenv: os.Getenv}, args, stdin, stdout, stderr)
}

func run(ctx context.Context, a *app, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCmd(&session{app: a})
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	// The completion command captures the output writer when it is created,
	// so it must be created after SetOut.
	localize(root)

	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(stderr, "trainlog: %v\n", err)
		return 1
	}
	return 0
}

func (s *session) today() workout.Date {
	return workout.DateOf(s.now())
}

// dbFile returns the database chosen by --db, then $TRAINLOG_DB, then the
// per-user config directory (%AppData%\trainlog on Windows).
func (s *session) dbFile() (string, error) {
	if s.dbPath != "" {
		return s.dbPath, nil
	}
	if path := s.getenv(dbEnv); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("не удалось определить папку для данных, укажите --db: %w", err)
	}
	return filepath.Join(dir, "trainlog", "trainlog.db"), nil
}

func (s *session) openStore(ctx context.Context) (*storage.Store, error) {
	path, err := s.dbFile()
	if err != nil {
		return nil, err
	}
	return storage.Open(ctx, path)
}

// dated strips storage bookkeeping from records.
func dated(records []storage.Record) []workout.Dated {
	items := make([]workout.Dated, len(records))
	for i, r := range records {
		items[i] = r.Dated
	}
	return items
}

func newRootCmd(s *session) *cobra.Command {
	root := &cobra.Command{
		Use:     "trainlog",
		Short:   "Дневник тренировок в терминале",
		Version: buildinfo.Get().Version,

		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().Var(namedString{&s.dbPath, "file"}, "db",
		"файл базы данных (по умолчанию $"+dbEnv+" или папка настроек пользователя)")

	root.AddCommand(
		newAddCmd(s),
		newTodayCmd(s),
		newLogCmd(s),
		newPeriodCmd(s, weekKind),
		newPeriodCmd(s, monthKind),
		newRecordsCmd(s),
		newExercisesCmd(s),
		newRenameCmd(s),
		newExportCmd(s),
		newBackupCmd(s),
		newTimerCmd(s),
		newGoalCmd(s),
		newEditCmd(s),
		newDeleteCmd(s),
		newUndoCmd(s),
		newCheckCmd(),
		newVersionCmd(),
	)
	return root
}

// localize replaces cobra's built-in English texts with Russian ones.
// It must run after all subcommands are added and the writers are set.
func localize(root *cobra.Command) {
	root.SetUsageTemplate(usageTemplate)
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	root.PersistentFlags().BoolP("help", "h", false, "показать справку")
	root.Flags().BoolP("version", "v", false, "показать версию")

	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	for _, c := range root.Commands() {
		switch c.Name() {
		case "help":
			c.Short = "Справка по любой команде"
			c.Long = ""
		case "completion":
			localizeCompletion(c)
		}
	}

	walk(root, func(c *cobra.Command) { c.DisableFlagsInUseLine = true })
}

func walk(c *cobra.Command, fn func(*cobra.Command)) {
	fn(c)
	for _, sub := range c.Commands() {
		walk(sub, fn)
	}
}

const usageTemplate = `Использование:{{if .Runnable}}
  {{.UseLine}}{{if .HasAvailableLocalFlags}} [флаги]{{end}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} <команда>{{end}}{{if gt (len .Aliases) 0}}

Синонимы:
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

Примеры:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

Команды:{{range .Commands}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Флаги:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Общие флаги:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

Подробнее о команде: {{.CommandPath}} <команда> --help{{end}}
`
