package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildpack"
	specbuildpack "learn-cnb-paketo/tools/cnb/internal/spec/buildpack"
)

func newBuildpackCheckCmd() *cobra.Command {
	var dir, order, dockerfile string
	cmd := &cobra.Command{
		Use:   "check",
		Short: "check buildpack layout, order and builder Dockerfile",
		RunE: func(cmd *cobra.Command, _ []string) error {
			metas, err := buildpack.Scan(dir)
			if err != nil {
				return failExecution(err)
			}
			entries, err := specbuildpack.ReadOrder(order)
			if err != nil {
				return failExecution(err)
			}
			errs := buildpack.Check(metas, entries, dockerfile)
			for _, e := range errs {
				fmt.Fprintln(cmd.ErrOrStderr(), e)
			}
			if len(errs) > 0 {
				return &exitError{code: ExitFailure}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "buildpack check ok")
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "buildpacks/paketo", "buildpacks source directory")
	cmd.Flags().StringVar(&order, "order", "project/offline-paketo/docker/common/order.toml", "order.toml path")
	cmd.Flags().StringVar(&dockerfile, "dockerfile", "project/offline-paketo/docker/variants/debian/builder.dockerfile", "builder Dockerfile")
	return cmd
}
