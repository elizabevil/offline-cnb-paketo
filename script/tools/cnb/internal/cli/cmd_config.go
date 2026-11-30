package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildconfig"
	specbuildconfig "learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "build variable registry",
	}
	cmd.AddCommand(newConfigListCmd())
	return cmd
}

func configPath() string {
	root, err := resolveRepo()
	if err != nil {
		return "build-vars.toml"
	}
	return filepath.Join(root, "build-vars.toml")
}

func newConfigListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list registered build variables",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := specbuildconfig.Read(configPath())
			if err != nil {
				return failExecution(err)
			}
			for _, v := range buildconfig.List(f) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", v.Name, v.Kind, v.Phase, v.Description)
			}
			return nil
		},
	}
}
