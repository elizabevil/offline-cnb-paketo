package cli

import (
	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/sbom"
)

func newSBOMCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "sbom", Short: "write buildpack SBOM records"}
	cmd.AddCommand(newSBOMLayerCmd())
	return cmd
}

func newSBOMLayerCmd() *cobra.Command {
	var o sbom.LayerOptions
	var output string
	cmd := &cobra.Command{
		Use:   "layer",
		Short: "write a CycloneDX layer SBOM",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := sbom.Validate(o); err != nil {
				return failExecution(err)
			}
			if err := sbom.Write(output, sbom.BuildLayer(o)); err != nil {
				return failExecution(err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", "", "output JSON path")
	cmd.Flags().StringVar(&o.Name, "name", "", "component name")
	cmd.Flags().StringVar(&o.Version, "version", "", "component version")
	cmd.Flags().StringVar(&o.Arch, "arch", "", "target architecture")
	cmd.Flags().StringVar(&o.PURL, "purl", "", "package URL")
	cmd.Flags().StringVar(&o.License, "license", "", "SPDX license id")
	cmd.Flags().StringVar(&o.LayerType, "layer-type", "build", "cnb layer type")
	return cmd
}
