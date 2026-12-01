package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildpack"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

func newGenerateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "generate", Short: "generate derived files"}
	cmd.AddCommand(newGenerateBuildpackOrderCmd())
	return cmd
}

func newGenerateBuildpackOrderCmd() *cobra.Command {
	var dir, order, assets string
	cmd := &cobra.Command{
		Use:   "buildpack-order",
		Short: "sync order.toml versions from buildpack.toml and assets",
		RunE: func(cmd *cobra.Command, _ []string) error {
			metas, err := buildpack.Scan(dir)
			if err != nil {
				return failExecution(err)
			}
			extra := map[string]string{}
			if assets != "" {
				data, err := os.ReadFile(assets)
				if err != nil {
					return failExecution(err)
				}
				manifestFile, _, err := manifest.Parse(data)
				if err != nil {
					return failExecution(err)
				}
				procfile, err := manifest.Find(manifestFile, "procfile")
				if err != nil {
					return failExecution(err)
				}
				extra["paketo-buildpacks/procfile"] = procfile.Version
			}
			changed, err := buildpack.SyncOrder(order, metas, extra)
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
	cmd.Flags().StringVar(&assets, "assets", "", "assets.toml path for asset-backed buildpacks")
	return cmd
}
