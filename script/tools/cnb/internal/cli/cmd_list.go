package cli

import (
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"

	"github.com/spf13/cobra"
)

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "list materials (TSV: id version kind platforms)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, err := open()
			if err != nil {
				return err
			}
			l := ctx.Manifest
			manifest.WriteList(cmd.OutOrStdout(), l)
			return nil
		},
	}
}
