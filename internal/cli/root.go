// Package cli wires trainlog commands to the terminal.
package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/buildinfo"
)

// Run executes the command line described by args and returns the process
// exit code. It never calls os.Exit, so it can be driven from tests.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := newRootCmd()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(stderr, "trainlog: %v\n", err)
		return 1
	}
	return 0
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:     "trainlog",
		Short:   "Дневник тренировок в терминале",
		Version: buildinfo.Get().Version,

		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
	}

	root.AddCommand(
		newCheckCmd(),
		newVersionCmd(),
	)

	localize(root)
	return root
}

// localize replaces cobra's built-in English texts with Russian ones.
// It must run after all subcommands are added.
func localize(root *cobra.Command) {
	root.SetUsageTemplate(usageTemplate)
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	root.PersistentFlags().BoolP("help", "h", false, "показать справку")
	root.Flags().BoolP("version", "v", false, "показать версию")

	root.InitDefaultHelpCmd()
	for _, c := range root.Commands() {
		if c.Name() == "help" {
			c.Short = "Справка по любой команде"
			c.Long = ""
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
