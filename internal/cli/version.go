package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/EvgenEng/trainlog/internal/buildinfo"
)

func newVersionCmd() *cobra.Command {
	var short bool

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Версия программы и сведения о сборке",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info := buildinfo.Get()
			if short {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), info.Version)
				return err
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), info)
			return err
		},
	}
	cmd.Flags().BoolVar(&short, "short", false, "вывести только номер версии")

	return cmd
}
