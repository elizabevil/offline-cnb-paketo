package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/render"
)

// newProfileCmd covers pipeline config: generate, validate, show.
func newProfileCmd() *cobra.Command {
	parent := &cobra.Command{Use: "profile", Args: cobra.NoArgs, RunE: runGroup, Short: "pipeline config: show"}
	var showOpts profileShowOptions
	showCmd := &cobra.Command{
		Use: "show <file>", Short: "print the config as structured data", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, _, err := loadProfileFile(args[0])
			if err != nil {
				return err
			}
			out, err := render.FormatStruct(f, showOpts.format)
			if err != nil {
				return failUsage(err)
			}
			fmt.Fprint(cmd.OutOrStdout(), out)
			return nil
		},
	}
	showCmd.Flags().StringVar(&showOpts.format, "format", "yaml", "output format: yaml | json")
	parent.AddCommand(showCmd)

	return parent
}

// profileShowOptions holds profile show flags.
type profileShowOptions struct {
	format string
}
