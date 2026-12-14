package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/buildpack"
)

// newBuildpackLayerCmd writes layer protocol artifacts:
// <layer>.toml ([types]) and <layer>/env/*.
// File naming and semantics are fixed by the CNB buildpack spec; keeping them here
// prevents each buildpack from hand-writing (and drifting from) them.
func newBuildpackLayerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "layer",
		Short: "write layer protocol artifacts ([types] and env files)",
	}

	var dir, typesArg string
	var setEnv, prependEnv, appendEnv, defaultEnv, overrideEnv, delimEnv []string

	envCmd := &cobra.Command{
		Use:   "env",
		Short: "write <layer>.toml types and <layer>/env/* files",
		RunE: func(_ *cobra.Command, _ []string) error {
			if dir == "" {
				return failExecution(errors.New("--layer is required"))
			}
			types, err := buildpack.ParseLayerTypes(typesArg)
			if err != nil {
				return failExecution(err)
			}
			var envs []buildpack.EnvEntry
			groups := []struct {
				args []string
				mode string
			}{
				{setEnv, buildpack.EnvModeSet},
				{prependEnv, buildpack.EnvModePrepend},
				{appendEnv, buildpack.EnvModeAppend},
				{defaultEnv, buildpack.EnvModeDefault},
				{overrideEnv, buildpack.EnvModeOverride},
				{delimEnv, buildpack.EnvModeDelim},
			}
			for _, g := range groups {
				for _, arg := range g.args {
					e, err := buildpack.ParseEnvEntry(arg, g.mode)
					if err != nil {
						return failExecution(err)
					}
					envs = append(envs, e)
				}
			}
			spec := buildpack.LayerSpec{Dir: dir, Types: types, Env: envs}
			if err := spec.Write(); err != nil {
				return failExecution(err)
			}
			return nil
		},
	}
	envCmd.Flags().StringVar(&dir, "layer", "", "layer directory (absolute path in the builder)")
	envCmd.Flags().StringVar(&typesArg, "types", "", "comma separated layer types: launch,build,cache")
	envCmd.Flags().StringArrayVar(&setEnv, "set", nil, "KEY=VALUE, written as env/KEY")
	envCmd.Flags().StringArrayVar(&prependEnv, "prepend", nil, "KEY=VALUE, written as env/KEY.prepend")
	envCmd.Flags().StringArrayVar(&appendEnv, "append", nil, "KEY=VALUE, written as env/KEY.append")
	envCmd.Flags().StringArrayVar(&defaultEnv, "default", nil, "KEY=VALUE, written as env/KEY.default")
	envCmd.Flags().StringArrayVar(&overrideEnv, "override", nil, "KEY=VALUE, written as env/KEY.override")
	envCmd.Flags().StringArrayVar(&delimEnv, "delim", nil, "KEY=DELIM, written as env/KEY.delim")
	cmd.AddCommand(envCmd)
	return cmd
}
