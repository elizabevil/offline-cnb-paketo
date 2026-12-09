package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/plan"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
	"learn-cnb-paketo/tools/cnb/internal/workspace"
)

// loadPipelineFile reads and parses a pipeline config.
func loadPipelineFile(path string) (*specpipeline.Config, []errs.Warning, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, failExecution(err)
	}
	f, warns, err := specpipeline.Parse(data)
	if err != nil {
		return nil, nil, failExecution(err)
	}
	return f, warns, nil
}

// newVariablesCmd prints every supported placeholder for a pipeline.
func newVariablesCmd() *cobra.Command {
	var target string
	cmd := &cobra.Command{
		Use:   "variables <profile>",
		Short: "list placeholders available in stage run commands",
		Long: "Print each supported ${...} placeholder with its resolved value and source.\n" +
			"Unknown placeholders fail at plan time with the same table in mind.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, _, err := loadPipelineFile(args[0])
			if err != nil {
				return err
			}
			applyPipelineOverrides(f)
			if errsOut := f.Validate(); len(errsOut) > 0 {
				for _, e := range errsOut {
					fmt.Fprintf(cmd.ErrOrStderr(), "  ✗ %v\n", e)
				}
				return &exitError{code: ExitFailure}
			}
			configDir, manifestPath := configRoots(f, args[0])
			ws, err := workspace.Open(workspace.Options{
				Repo: opts.repo, ManifestPath: manifestPath, Platform: manifest.Platform(opts.platform),
			})
			if err != nil {
				return failExecution(err)
			}
			rows, err := plan.Placeholders(f, ws.Manifest, plan.Options{
				ConfigDir: configDir, Materials: filepath.Dir(manifestPath), Repo: ws.Root, Bundle: ws.Bundle,
				Target: target,
			})
			if err != nil {
				return failExecution(err)
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "PLACEHOLDER\tVALUE\tSOURCE")
			for _, r := range rows {
				fmt.Fprintf(w, "${%s}\t%s\t%s\n", r.Name, r.Value, r.Source)
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringVar(&target, "target", "", "show placeholders for this target id (default: first)")
	return cmd
}
