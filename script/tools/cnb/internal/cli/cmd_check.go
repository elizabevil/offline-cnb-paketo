package cli

import (
	"errors"
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/jsonx"
	"path/filepath"
	"slices"
	"sort"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/check"
)

const (
	jsonSchemaVersion = 1
	projectsDir       = "project"

	formatText  = "text"
	formatJSON  = "json"
	formatQuiet = "quiet"

	// Status icons shared by CLI reports.
	markOK      = "✓"
	markFailed  = "✗"
	markWarning = "!"
)

type checkOptions struct {
	all       bool
	scopes    []string
	assets    string
	pipeline  string
	buildVars string
	format    string
	strict    bool
	failFast  bool
}

func newCheckCmd() *cobra.Command {
	o := &checkOptions{}
	cmd := &cobra.Command{
		Use:   "check [project...]",
		Short: "run static project checks",
		Long:  "check layout, images, pipeline, buildpack, config and materials for each project.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCheck(cmd, args, o)
		},
	}
	cmd.Flags().BoolVar(&o.all, "all", false, "check all project/*")
	cmd.Flags().StringVar(&o.assets, "assets", "", "standalone assets.toml path")
	cmd.Flags().StringVar(&o.pipeline, "pipeline", "", "standalone pipeline.toml path")
	cmd.Flags().StringVar(&o.buildVars, "build-vars", "", "standalone build-vars.toml path")
	cmd.Flags().StringArrayVar(&o.scopes, "scope", nil, "layout|images|pipeline|buildpack|config|materials (repeatable)")
	cmd.Flags().StringVar(&o.format, "format", formatText, "text|json|quiet")
	cmd.Flags().BoolVar(&o.strict, "strict", false, "treat warnings as errors")
	cmd.Flags().BoolVar(&o.failFast, "fail-fast", false, "stop after first failing project")
	return cmd
}

func runCheck(cmd *cobra.Command, args []string, o *checkOptions) error {
	if o.all && len(args) > 0 {
		return &exitError{code: ExitUsage, msg: "--all cannot be combined with project paths"}
	}
	projects, err := checkProjects(args, o.all)
	if err != nil {
		return failExecution(err)
	}
	if o.format != formatText && o.format != formatJSON && o.format != formatQuiet {
		return &exitError{code: ExitUsage, msg: "invalid --format: " + o.format}
	}
	for _, s := range o.scopes {
		if !validScope(s) {
			return &exitError{code: ExitUsage, msg: "invalid --scope: " + s}
		}
	}
	repo, err := resolveRepo()
	if err != nil {
		return failExecution(err)
	}
	var reports []check.Report
	failed := false
	for _, p := range projects {
		r := check.Run(check.Options{Project: p, Repo: repo, Scopes: o.scopes, Assets: o.assets, Pipeline: o.pipeline, BuildVars: o.buildVars, Strict: o.strict})
		r.Sort()
		reports = append(reports, r)
		if r.HasError() {
			failed = true
			if o.failFast {
				break
			}
		}
	}
	if err := printReports(cmd, reports, o.format); err != nil {
		return err
	}
	if failed {
		return &exitError{code: ExitFailure}
	}
	return nil
}

func checkProjects(args []string, all bool) ([]string, error) {
	if !all {
		if len(args) == 0 {
			return nil, errors.New("specify project paths or --all")
		}
		return args, nil
	}
	root, err := resolveRepo()
	if err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(root, projectsDir, "*"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range paths {
		if fsutil.DirExists(p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil, errors.New("no projects found under project/*")
	}
	return out, nil
}

func validScope(s string) bool {
	return slices.Contains(check.Scopes(), s)
}

func printReports(cmd *cobra.Command, reports []check.Report, format string) error {
	if format == formatJSON {
		return printJSON(cmd, reports)
	}
	errors := 0
	for _, r := range reports {
		if format != formatQuiet {
			fmt.Fprintln(cmd.OutOrStdout(), r.Project)
		}
		for _, scope := range r.Scopes {
			scopeErrs, scopeWarns := 0, 0
			for _, f := range r.Findings {
				if f.Scope != scope {
					continue
				}
				switch f.Level {
				case check.LevelError:
					scopeErrs++
				case check.LevelWarning:
					scopeWarns++
				}
			}
			if format != formatQuiet {
				// The mark reflects the real level: only error fails; warning is a notice.
				mark := markOK
				switch {
				case scopeErrs > 0:
					mark = markFailed
				case scopeWarns > 0:
					mark = markWarning
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %s %s\n", mark, scope)
			}
			for _, f := range r.Findings {
				if f.Scope != scope {
					continue
				}
				if format == formatQuiet && f.Level != check.LevelError {
					continue
				}
				line := fmt.Sprintf("[%s] %s: %s", f.Scope, f.Path, f.Message)
				if f.Path == "" {
					line = fmt.Sprintf("[%s] %s", f.Scope, f.Message)
				}
				fmt.Fprintln(cmd.OutOrStdout(), line)
				if f.Level == check.LevelError {
					errors++
				}
			}
		}
	}
	if format == formatText {
		fmt.Fprintf(cmd.OutOrStdout(), "%d project(s), %d error(s)\n", len(reports), errors)
	}
	return nil
}

func printJSON(cmd *cobra.Command, reports []check.Report) error {
	data, err := jsonx.MarshalIndent(struct {
		SchemaVersion int            `json:"schema_version"`
		Projects      []check.Report `json:"projects"`
	}{jsonSchemaVersion, reports}, "  ")
	if err != nil {
		return failExecution(err)
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), string(data))
	return err
}
