package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildpack"
)

func newBuildpackOrderCmd() *cobra.Command {
	var dir, order string
	var write bool
	cmd := &cobra.Command{
		Use:   "order",
		Short: "sync order.toml versions from buildpack.toml",
		RunE: func(cmd *cobra.Command, _ []string) error {
			metas, err := buildpack.Scan(dir)
			if err != nil {
				return failExecution(err)
			}
			changed, err := buildpack.SyncOrder(order, metas)
			if err != nil {
				return failExecution(err)
			}
			if !write && changed {
				fmt.Fprintln(cmd.OutOrStdout(), "order needs sync")
				return &exitError{code: ExitFailure}
			}
			if changed {
				fmt.Fprintln(cmd.OutOrStdout(), "order updated")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "buildpacks/paketo", "buildpacks source directory")
	cmd.Flags().StringVar(&order, "order", "", "order.toml path")
	cmd.Flags().BoolVar(&write, "write", false, "write changes")
	return cmd
}
