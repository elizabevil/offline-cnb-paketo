package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/sbom"
)

const (
	outputFlag       = "output"
	outputFlagHelp   = "output JSON path"
	defaultLayerType = "build"
)

// sbomLayerOptions holds flags for the layer subcommand.
type sbomLayerOptions struct {
	sbom.LayerOptions
	output string
}

// sbomCollectOptions holds input and output paths for a collector subcommand.
type sbomCollectOptions struct {
	input  string
	output string
}

// sbomCollector describes a dependency collector subcommand.
type sbomCollector struct {
	collect  func(string) (sbom.Document, error)
	use      string
	short    string
	flag     string
	flagHelp string
}

func newBuildpackSBOMCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "sbom", Short: "write buildpack SBOM records"}
	cmd.AddCommand(
		newSBOMLayerCmd(),
		newSBOMCollectCmd(sbomCollector{
			collect:  sbom.CollectGo,
			use:      "go",
			short:    "write a CycloneDX SBOM from a Go binary",
			flag:     "binary",
			flagHelp: "Go binary path",
		}),
		newSBOMCollectCmd(sbomCollector{
			collect:  sbom.CollectPython,
			use:      "python",
			short:    "write a CycloneDX SBOM from a virtualenv",
			flag:     "venv",
			flagHelp: "virtualenv directory",
		}),
		newSBOMCollectCmd(sbomCollector{
			collect:  sbom.CollectNode,
			use:      "node",
			short:    "write a CycloneDX SBOM from node_modules",
			flag:     "modules",
			flagHelp: "node_modules directory",
		}),
	)
	return cmd
}

func newSBOMLayerCmd() *cobra.Command {
	var o sbomLayerOptions
	cmd := &cobra.Command{
		Use:   "layer",
		Short: "write a CycloneDX layer SBOM",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := o.Validate(); err != nil {
				return failExecution(err)
			}
			if err := requireNonEmpty(outputFlag, o.output); err != nil {
				return failUsage(err)
			}
			if err := sbom.Write(o.output, sbom.BuildLayer(o.LayerOptions)); err != nil {
				return failExecution(err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&o.output, outputFlag, "", outputFlagHelp)
	cmd.Flags().StringVar(&o.Name, "name", "", "component name")
	cmd.Flags().StringVar(&o.Version, "version", "", "component version")
	cmd.Flags().StringVar(&o.Arch, "arch", "", "target architecture")
	cmd.Flags().StringVar(&o.PURL, "purl", "", "package URL")
	cmd.Flags().StringVar(&o.License, "license", "", "SPDX license id")
	cmd.Flags().StringVar(&o.LayerType, "layer-type", defaultLayerType, "cnb layer type")
	return cmd
}

func newSBOMCollectCmd(c sbomCollector) *cobra.Command {
	var o sbomCollectOptions
	cmd := &cobra.Command{
		Use:   c.use,
		Short: c.short,
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := requireNonEmpty(c.flag, o.input); err != nil {
				return failUsage(err)
			}
			if err := requireNonEmpty(outputFlag, o.output); err != nil {
				return failUsage(err)
			}
			doc, err := c.collect(o.input)
			if err != nil {
				return failExecution(err)
			}
			if err := sbom.Write(o.output, doc); err != nil {
				return failExecution(err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&o.input, c.flag, "", c.flagHelp)
	cmd.Flags().StringVar(&o.output, outputFlag, "", outputFlagHelp)
	return cmd
}

// requireNonEmpty reports a required flag; field has no leading dashes.
func requireNonEmpty(field, value string) error {
	if value == "" {
		return fmt.Errorf("--%s required", field)
	}
	return nil
}
