package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/project"
)

func newProjectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "project layout checks",
	}
	cmd.AddCommand(newProjectCheckCmd())
	return cmd
}

func newProjectCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <project-a> <project-b>",
		Short: "check docker/ layout and images.toml parity",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := project.Check(args[0])
			b := project.Check(args[1])
			errs := project.Compare(args[0], a, args[1], b)
			if len(errs) > 0 {
				for _, e := range errs {
					fmt.Fprintln(cmd.ErrOrStderr(), e)
				}
				return &exitError{code: ExitFailure}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "layout ok: %s <-> %s\n", args[0], args[1])
			return nil
		},
	}
}
