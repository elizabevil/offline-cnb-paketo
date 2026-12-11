package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/container"
	"learn-cnb-paketo/tools/cnb/internal/plan"
)

type imageBuildOptions struct {
	cli        string
	file       string
	platform   string
	contextDir string
	tags       []string
	buildArgs  []string
	contexts   []string
	timeout    time.Duration
}

func newImageBuildCmd() *cobra.Command {
	o := &imageBuildOptions{}
	cmd := &cobra.Command{
		Use:   "build",
		Short: "build an image with podman or docker",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				o.contextDir = args[0]
			}
			return runImageBuild(cmd.Context(), o)
		},
	}
	cmd.Flags().StringVar(&o.cli, container.CNBFlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVarP(&o.file, container.CNBFlagFile, "f", "", "Dockerfile path")
	cmd.Flags().StringVar(&o.platform, container.CNBFlagPlatform, "", "linux/amd64 | linux/arm64")
	cmd.Flags().StringVar(&o.contextDir, container.CNBFlagContext, ".", "build context")
	cmd.Flags().StringArrayVarP(&o.tags, container.CNBFlagTag, "t", nil, "image tag (repeatable)")
	cmd.Flags().StringArrayVar(&o.buildArgs, container.CNBFlagBuildArg, nil, "KEY=VALUE (repeatable)")
	cmd.Flags().StringArrayVar(&o.contexts, container.CNBFlagBuildContext, nil, "name=path (repeatable)")
	cmd.Flags().DurationVar(&o.timeout, "timeout", plan.DefaultTimeout, "build timeout")
	return cmd
}

func runImageBuild(ctx context.Context, o *imageBuildOptions) error {
	r, err := imageRuntime(o.cli, o.timeout)
	if err != nil {
		return failExecution(err)
	}
	m := map[string]string{}
	for _, raw := range o.contexts {
		k, v, ok := strings.Cut(raw, "=")
		if !ok || k == "" || v == "" {
			return failExecution(fmt.Errorf("invalid build-context %q", raw))
		}
		m[k] = v
	}
	return failExecution(r.Build(ctx, container.BuildOptions{
		File: o.file, Tags: o.tags, Platform: o.platform,
		BuildArgs: o.buildArgs, BuildContexts: m, Context: o.contextDir,
	}))
}
