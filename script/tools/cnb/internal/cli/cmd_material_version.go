package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/materials"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// newMaterialsVersionCmd prints the default material version for build args.

func newMaterialsVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version <id>",
		Short: "print the default version of a material",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			l, _, _, err := open()
			if err != nil {
				return err
			}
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
			l, platform, bundle, err := open()
			if err != nil {
				return err
			}
			a, err := manifest.Find(l, manifest.Ref(args[0]))
			if err != nil {
				return failExecution(err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), filepath.Join(bundle, string(platform), materials.BinariesDir, a.Dir()))
			return err
		},
	}
}
