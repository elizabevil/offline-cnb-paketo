package cli

import (
	"fmt"
	"github.com/spf13/cobra"
	"strings"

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
	return buildconfig.Path(root)
}

func newConfigListCmd() *cobra.Command {
	var buildVars string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "list registered build variables",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := buildVars
			if path == "" {
				path = configPath()
			}
			f, err := specbuildconfig.Read(path)
			if err != nil {
				return failExecution(err)
			}
			for _, v := range buildconfig.List(f) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n",
					v.Name, v.Owner, strings.Join(v.Readers, ","), v.Description)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&buildVars, "build-vars", "", "build-vars.toml path")
	return cmd
}
