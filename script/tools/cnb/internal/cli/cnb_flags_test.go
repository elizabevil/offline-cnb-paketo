package cli

import (
	"slices"
	"testing"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/container"
	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

// TestCNBFlagsExist checks that every cnb flag the container package encodes
// really exists in the CLI command tree.
//
// The flag names belong to the cnb CLI (the container package encodes them for
// the pipeline); this test pins the two together so renaming a flag cannot
// silently produce a broken command line.
func TestCNBFlagsExist(t *testing.T) {
	cases := []struct {
		path  []string
		flags []string
	}{
		{[]string{"image", "build"}, []string{
			container.CNBFlagCLI, container.CNBFlagFile, container.CNBFlagTag,
			container.CNBFlagBuildArg, container.CNBFlagBuildContext,
			container.CNBFlagPlatform, container.CNBFlagContext,
		}},
		{[]string{"image", "save"}, []string{
			container.CNBFlagCLI, container.CNBFlagImage, container.CNBFlagArchive,
			container.CNBFlagFormat, container.CNBFlagChecksum,
		}},
	}
	for _, c := range cases {
		cmd := findCommand(t, c.path...)
		for _, flag := range c.flags {
			if cmd.Flags().Lookup(flag) == nil {
				t.Errorf("cnb flag %q does not exist on `cnb %s`", flag, c.path[0]+" "+c.path[1])
			}
		}
	}
}

// TestCNBSubcommandsAreAllowed checks that the cnb subcommands the container
// package encodes are part of the protocol's allowlist: a stage may only call
// cnb subcommands the protocol defines.
func TestCNBSubcommandsAreAllowed(t *testing.T) {
	for _, sub := range []string{container.CNBSubcommandImage} {
		if !slices.Contains(pipeline.StageCommands(), sub) {
			t.Errorf("cnb subcommand %q is not in the allowlist %v", sub, pipeline.StageCommands())
		}
	}
}

// findCommand returns the command at the given path (e.g. "image", "build").
func findCommand(t *testing.T, path ...string) *cobra.Command {
	t.Helper()
	cmds := newRootCmd().Commands()
	var found *cobra.Command
	for _, name := range path {
		found = nil
		for _, c := range cmds {
			if c.Name() == name {
				found = c
				break
			}
		}
		if found == nil {
			t.Fatalf("command %q not found in the cnb command tree", name)
		}
		cmds = found.Commands()
	}
	return found
}
