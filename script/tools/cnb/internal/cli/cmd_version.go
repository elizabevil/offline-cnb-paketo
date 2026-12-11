package cli

import (
	"fmt"

	"learn-cnb-paketo/tools/cnb/internal/jsonx"
	"learn-cnb-paketo/tools/cnb/internal/version"

	"github.com/spf13/cobra"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "version information", Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			data, err := jsonx.MarshalIndent(version.Get(), "", "  ")
			if err != nil {
				return
			}
			fmt.Fprintln(cmd.OutOrStdout(), string(data))
		},
	}
}
