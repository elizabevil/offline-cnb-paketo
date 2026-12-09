package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// newMaterialsVersionCmd prints the default material version for build args.

func newMaterialsVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version <id>",
		Short: "print the default version of a material",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, err := open()
			if err != nil {
				return err
			}
			l := ctx.Manifest
			a, err := manifest.Find(l, manifest.Ref(args[0]))
			if err != nil {
				return failExecution(err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), a.Version)
			return err
		},
	}
}

// newMaterialsPathCmd prints the bundle directory of the default material.
func newMaterialsPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "path <id>",
		Short: "print the bundle path of a material",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, err := open()
			if err != nil {
				return err
			}
			platform, err := ctx.RequirePlatform()
			if err != nil {
				return err
			}
			l, bundle := ctx.Manifest, ctx.Bundle
			a, err := manifest.Find(l, manifest.Ref(args[0]))
			if err != nil {
				return failExecution(err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), filepath.Join(bundle, string(platform), protocol.DirBinaries, a.Dir()))
			return err
		},
	}
}
