package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newPlatformsCmd() *cobra.Command {
	return &cobra.Command{
		Use: "platforms", Short: "platform matrix (comma separated)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, err := open()
			if err != nil {
				return err
			}
			l := ctx.Manifest
			fmt.Fprintln(cmd.OutOrStdout(), strings.Join(l.Platforms(), ","))
			return nil
		},
	}
}
