// Package cli implements the cnb command line: cobra commands, flags, and output.
package cli

import (
	"errors"
	"fmt"
	"os"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
	"learn-cnb-paketo/tools/cnb/internal/workspace"
)

// opts holds global command line options.
var opts options

// Version metadata comes from internal/version buildinfo.

type options struct {
	lockPath string
	bundle   string
	platform string
	registry string
	strict   bool
	quiet    bool
	repo     string
	// target selects a single pipeline target by id.
	target string
}

// exitError carries an exit code; an empty msg means the caller already printed it.
type exitError struct {
	code int
	msg  string
}

func (e *exitError) Error() string {
	if e.msg == "" {
		return fmt.Sprintf("exit %d", e.code)
	}
	return e.msg
}

func open() (*manifest.File, manifest.Platform, string, error) {
	ctx, err := workspace.Open(workspace.Options{
		Repo: opts.repo, LockPath: opts.lockPath, Bundle: opts.bundle, Platform: manifest.Platform(opts.platform),
	})
	if err != nil {
		return nil, "", "", err
	}
	return ctx.Lock, ctx.Platform, ctx.Bundle, nil
}

// resolveRepo resolves the project root through the workspace package, so the
// CLI and the library agree on every fallback (including the current directory).
func resolveRepo() (string, error) {
	root, err := workspace.Resolve(opts.repo)
	if err != nil {
		return "", errs.Wrap("locate repo root", err)
	}
	return root, nil
}

// applyPipelineOverrides applies explicitly given CLI values to the pipeline
// config.
//
// Only flags that were actually passed override the config: when the flag is
// empty the config value wins, and when both are empty the protocol default is
// filled in by pipeline.Validate.
func applyPipelineOverrides(f *specpipeline.File) {
	if f == nil {
		return
	}
	if opts.registry != "" {
		f.Project.Registry = opts.registry
	}
}

// workspaceLockPath is a thin wrapper for callers that only need the path.

// mustProfilePath returns project/<name>/pipeline.toml relative to the project root.

// Execute runs the CLI and maps exitError to a process exit code.
func Execute() {
	if err := newRootCmd().Execute(); err != nil {
		if ee, ok := errors.AsType[*exitError](err); ok {
			if ee.msg != "" {
				fmt.Fprintf(os.Stderr, "cnb: %s\n", ee.msg)
			}
			os.Exit(ee.code)
		}
		fmt.Fprintf(os.Stderr, "cnb: %v\n", err)
		os.Exit(1)
	}
}
