package cli

import (
	"github.com/spf13/cobra"
)

// newMaterialsCmd is the materials group: listing, sync, hashes, local publish.
func newMaterialsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "materials",
		Args:  cobra.NoArgs,
		RunE:  runGroup,
		Short: "asset management (lock, bundle, hashes)",
	}
	cmd.AddCommand(
		newListCmd(), newPlatformsCmd(),
		newVerifyCmd(), newHashCmd(), newUpdateCmd(), newStageCmd(), newLockCmd(), newMaterialsFetchCmd(),
		newMaterialsVersionCmd(), newMaterialsPathCmd(),
	)
	return cmd
}

// newPipelineCmd is the pipeline group: plan, run, doctor, static checks.
func newPipelineCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pipeline",
		Args:  cobra.NoArgs,
		RunE:  runGroup,
		Short: "build pipeline (plan, run, checks)",
	}
	cmd.AddCommand(
		newPlanCmd(), newRunCmd(), newProfileCmd(), newVariablesCmd(),
	)
	return cmd
}

// newBuildpackCmd is the buildpack group: layout, metadata, and SBOM.
func newBuildpackCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "buildpack",
		Args:  cobra.NoArgs,
		RunE:  runGroup,
		Short: "buildpack tooling (layout, metadata, SBOM)",
	}
	cmd.AddCommand(newBuildpackLayoutCmd(), newBuildpackArgsCmd(), newBuildpackLayerCmd(), newBuildpackSBOMCmd())
	return cmd
}

func runGroup(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return &exitError{code: ExitUsage, msg: "unknown command: " + args[0]}
	}
	return cmd.Help()
}
