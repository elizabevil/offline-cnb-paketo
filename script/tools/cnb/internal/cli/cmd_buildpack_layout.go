package cli

import (
	"errors"
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/log"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildpack"
)

func newBuildpackLayoutCmd() *cobra.Command {
	var dir, out, vendor string
	cmd := &cobra.Command{
		Use:   "layout",
		Short: "generate /cnb/buildpacks layout from buildpack.toml",
		RunE: func(_ *cobra.Command, _ []string) error {
			if dir == "" || out == "" {
				return failExecution(errors.New("--dir and --out are required"))
			}
			if err := buildpack.Layout(dir, out, vendor); err != nil {
				return failExecution(err)
			}
			log.Info("buildpack layout written", "dir", dir, "out", out)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "buildpacks source directory")
	cmd.Flags().StringVar(&out, "out", "", "layout output directory")
	cmd.Flags().StringVar(&vendor, "vendor", "", "vendored buildpack binaries directory (default <dir>/../vendor)")
	return cmd
}

func newBuildpackArgsCmd() *cobra.Command {
	var dir, format string
	cmd := &cobra.Command{
		Use:   "args",
		Short: "print builder build args from buildpack.toml",
		RunE: func(cmd *cobra.Command, _ []string) error {
			metas, err := buildpack.Scan(dir)
			if err != nil {
				return failExecution(err)
			}
			for _, kv := range buildpack.Args(metas) {
				switch format {
				case "shell":
					fmt.Fprintf(cmd.OutOrStdout(), "--build-arg %s=%s\n", kv[0], kv[1])
				default:
					fmt.Fprintf(cmd.OutOrStdout(), "%s=%s\n", kv[0], kv[1])
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "buildpacks source directory")
	cmd.Flags().StringVar(&format, "format", "shell", "shell | env")
	return cmd
}
