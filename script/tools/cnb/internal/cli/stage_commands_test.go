package cli

import (
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

// TestStageCommandsExist checks that every allowlisted stage command really
// exists in the CLI command tree.
//
// The allowlist belongs to the protocol (what a stage may call); the command
// tree belongs to the CLI. This test pins the two together so the protocol does
// not have to duplicate the command list.
func TestStageCommandsExist(t *testing.T) {
	root := newRootCmd()
	children := map[string]bool{}
	for _, c := range root.Commands() {
		children[c.Name()] = true
	}
	for _, name := range pipeline.StageCommands() {
		if !children[name] {
			t.Errorf("stage command %q does not exist in the cnb command tree", name)
		}
	}
}

// TestStageCommandsExcludePipeline keeps recursion entrypoints out of the
// allowlist: a stage must not invoke the pipeline itself.
func TestStageCommandsExcludePipeline(t *testing.T) {
	for _, name := range pipeline.StageCommands() {
		if name == "pipeline" || name == "help" || name == "completion" {
			t.Errorf("stage command %q must not be allowed", name)
		}
	}
}
