package cli

import (
	"context"
	"fmt"
	"io"
	"learn-cnb-paketo/tools/cnb/internal/jsonx"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/log"
	"learn-cnb-paketo/tools/cnb/internal/plan"
	"learn-cnb-paketo/tools/cnb/internal/plan/exec"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
	"learn-cnb-paketo/tools/cnb/internal/workspace"
)

// loadPipeline parses a pipeline config and builds the execution plan.
func loadPipeline(path string) (*specpipeline.Config, *plan.Plan, error) {
	f, err := loadPipelineFile(path)
	if err != nil {
		return nil, nil, err
	}
	applyPipelineOverrides(f)
	if errsOut := f.Validate(); len(errsOut) > 0 {
		for _, e := range errsOut {
			fmt.Fprintf(os.Stderr, "  ✗ %v\n", e)
		}
		return nil, nil, &exitError{code: ExitFailure}
	}
	configDir, manifestPath := configRoots(f, path)
	ctx, err := workspace.Open(workspace.Options{
		Repo:         opts.repo,
		ManifestPath: manifestPath,
		Platform:     manifest.Platform(opts.platform),
	})
	if err != nil {
		return nil, nil, err
	}
	p, err := plan.Build(f, ctx.Manifest, plan.Options{
		ConfigDir: configDir,
		Materials: filepath.Dir(manifestPath),
		Repo:      ctx.Root,
		Bundle:    ctx.Bundle,
		Target:    opts.target,
	})
	if err != nil {
		return nil, nil, failExecution(err)
	}
	return f, p, nil
}

// configRoots derives the two paths a pipeline needs.
//
//   - config directory: the directory holding the pipeline file; every declared
//     path (dockerfile / context / contexts / workdir / script) is anchored
//     there, so the config can be moved together with its directory.
//   - material manifest: materials.manifest (relative to the config directory),
//     defaulting to <config>/assets.toml.
func configRoots(f *specpipeline.Config, pipelinePath string) (configDir, manifest string) {
	absProfile := mustAbs(pipelinePath)
	configDir = filepath.Dir(absProfile)
	manifest = f.Materials.Manifest
	if manifest == "" {
		manifest = "assets.toml"
	}
	if !filepath.IsAbs(manifest) {
		manifest = filepath.Join(configDir, manifest)
	}
	if opts.manifestPath != "" {
		manifest = opts.manifestPath
	}
	return configDir, manifest
}

// mustAbs makes a path absolute, returning it unchanged on error.
func mustAbs(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// newPlanCmd prints the execution plan (final argv per stage).
func newPlanCmd() *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "plan <profile>",
		Short: "print the execution plan (stages + final argv)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, p, err := loadPipeline(args[0])
			if err != nil {
				return err
			}
			switch format {
			case formatJSON:
				return writePlanJSON(cmd.OutOrStdout(), p)
			default:
				printPlan(cmd.OutOrStdout(), p)
				return nil
			}
		},
	}
	cmd.Flags().StringVar(&format, "format", formatText, "output format: text | json")
	cmd.Flags().StringVar(&opts.target, "target", "", "build only this target (id or <platform>/<variant>/<libc>; default: all)")
	return cmd
}

// printPlan renders the plan as text.
func printPlan(out io.Writer, p *plan.Plan) {
	fmt.Fprintf(out, "project: %s\n", p.Project)
	fmt.Fprintf(out, "bundle: %s\n", p.Bundle)
	fmt.Fprintf(out, "targets: %s\n", joinComma(p.Targets))
	fmt.Fprintln(out, "stages:")
	for i, st := range p.Stages {
		label := st.Name
		if st.Target != "" {
			label = st.Name + " [" + st.Target + "]"
		}
		fmt.Fprintf(out, "  %d. %s\n", i+1, label)
		if st.Description != "" {
			fmt.Fprintf(out, "     # %s\n", st.Description)
		}
		fmt.Fprintf(out, "     cd %s\n", st.Workdir)
		fmt.Fprintf(out, "     [%s]\n", joinArgs(st.Argv))
	}
}

// joinArgs renders an argv for display.
func joinArgs(argv []string) string { return strings.Join(argv, " ") }

// joinComma renders a list for display.
func joinComma(list []string) string { return strings.Join(list, ", ") }

// writePlanJSON renders the plan as JSON.
func writePlanJSON(out io.Writer, p *plan.Plan) error {
	type stageJSON struct {
		Name        string   `json:"name"`
		Target      string   `json:"target,omitempty"`
		Description string   `json:"description,omitempty"`
		Argv        []string `json:"argv"`
		Workdir     string   `json:"workdir"`
		Env         []string `json:"env,omitempty"`
	}
	type planJSON struct {
		Project string      `json:"project"`
		Bundle  string      `json:"bundle"`
		Targets []string    `json:"targets"`
		Stages  []stageJSON `json:"stages"`
	}
	doc := planJSON{Project: p.Project, Bundle: p.Bundle, Targets: p.Targets}
	for _, st := range p.Stages {
		doc.Stages = append(doc.Stages, stageJSON{
			Name: st.Name, Target: st.Target, Description: st.Description,
			Argv: st.Argv, Workdir: st.Workdir, Env: st.Env,
		})
	}
	return jsonx.Encode(out, doc)
}

// newRunCmd executes the plan stage by stage.
func newRunCmd() *cobra.Command {
	var (
		dryRun bool
		from   string
		until  string
	)
	cmd := &cobra.Command{
		Use:   "run <profile>",
		Short: "run the pipeline in dependency order",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			_, p, err := loadPipeline(args[0])
			if err != nil {
				return err
			}
			if dryRun {
				// Print what would run, reusing the plan renderer and its
				// writer: the exec layer does not print on its own.
				printPlan(c.OutOrStdout(), p)
				return nil
			}
			if _, err := exec.Run(context.Background(), p, exec.Options{From: from, Until: until}); err != nil {
				return failExecution(err)
			}
			log.Info("pipeline done", "project", p.Project)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print commands without executing")
	cmd.Flags().StringVar(&from, "from", "", "start at this stage, skipping earlier ones")
	cmd.Flags().StringVar(&until, "until", "", "stop after this stage (inclusive)")
	cmd.Flags().StringVar(&opts.target, "target", "", "run only this target (id or <platform>/<variant>/<libc>; default: all)")
	return cmd
}
