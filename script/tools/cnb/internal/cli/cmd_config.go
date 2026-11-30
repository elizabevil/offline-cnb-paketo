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
	cmd.AddCommand(newConfigListCmd(), newConfigCheckCmd())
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

func newConfigCheckCmd() *cobra.Command {
	var vars string
	var envFiles []string
	var strict bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "validate build-vars.toml",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if vars == "" {
				vars = configPath()
			}
			f, err := specbuildconfig.Read(vars)
			if err != nil {
				return failExecution(err)
			}
			errs := buildconfig.Check(f)
			for _, file := range envFiles {
				env, parseErrs := buildconfig.EnvFile(file)
				errs = append(errs, parseErrs...)
				errs = append(errs, buildconfig.CheckValues(f, env, strict)...)
			}
			for _, e := range errs {
				fmt.Fprintln(cmd.ErrOrStderr(), e)
			}
			if len(errs) > 0 {
				return &exitError{code: ExitFailure}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "config ok")
			return nil
		},
	}
	cmd.Flags().StringVar(&vars, "vars", "", "build-vars.toml path")
	cmd.Flags().StringArrayVar(&envFiles, "env-file", nil, "dotenv file to validate")
	cmd.Flags().BoolVar(&strict, "strict", false, "treat unregistered variables as errors")
	return cmd
}
