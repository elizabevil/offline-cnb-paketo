package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildpack"
)

func newGenerateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "generate", Short: "generate derived files"}
	cmd.AddCommand(newGenerateBuildpackOrderCmd())
	return cmd
}

func newGenerateBuildpackOrderCmd() *cobra.Command {
	var dir, order string
	cmd := &cobra.Command{
		Use:   "buildpack-order",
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
			if changed {
				fmt.Fprintln(cmd.OutOrStdout(), "order updated")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "buildpacks/paketo", "buildpacks source directory")
	cmd.Flags().StringVar(&order, "order", "", "order.toml path")
	return cmd
}
