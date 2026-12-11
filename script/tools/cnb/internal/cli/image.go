package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/spec/imagefmt"
)

// newImageCmd is the generic image format conversion entry point.
func newImageCmd() *cobra.Command {
	parent := &cobra.Command{Use: "image", Short: "image archive format conversion (docker-archive / oci-layout)"}

	var to, pick string
	convert := &cobra.Command{
		Use:   "convert <src> <dst>",
		Short: "convert between OCI layout and docker-archive",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src, dst := args[0], args[1]
			// An archive with several images needs an explicit pick
			// (--image <digest|tag>); never take the first one silently.
			var (
				img  *imagefmt.Image
				from string
				err  error
			)
			if pick != "" {
				img, from, err = imagefmt.OpenSelect(src, pick)
			} else {
				img, from, err = imagefmt.Open(src)
			}
			if err != nil {
				return failExecution(err)
			}
			if to == "" {
				to = imagefmt.FormatOCILayout
			}
			if to == from {
				return &exitError{code: ExitUsage, msg: fmt.Sprintf("source and target formats are identical (%s)", to)}
			}
			if err := img.Write(to, dst); err != nil {
				return failExecution(err)
			}
			layers, _ := img.V1.Layers()
			fmt.Fprintf(cmd.OutOrStdout(), "  ✓ %s → %s (%d layers, tags %v)\n", from, to, len(layers), img.RepoTags)
			return nil
		},
	}
	convert.Flags().StringVar(&to, "to", imagefmt.FormatOCILayout, "target format: oci-layout | docker-archive")
	convert.Flags().StringVar(&pick, "image", "", "pick one image when the archive holds several (digest for oci-layout, tag for docker-archive)")

	// ls lists every image in the archive (multi-image and multi-arch indexes).
	ls := &cobra.Command{
		Use:   "ls <archive>",
		Short: "list images in an archive (oci-layout dir or docker-archive tar)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := imagefmt.List(args[0])
			if err != nil {
				return failExecution(err)
			}
			for _, d := range items {
				fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", d.String())
			}
			return nil
		},
	}
	parent.AddCommand(convert, ls)
	parent.AddCommand(
		newImageBuildCmd(), newImageLoadCmd(), newImageSaveCmd(), newImageExistsCmd(),
		newImageRunCmd(), newImageRmCmd(), newImageLogsCmd(),
		newImagePushCmd(), newImageManifestCmd(),
	)
	return parent
}
