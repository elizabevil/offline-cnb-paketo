package cli

import (
	"encoding/json"
	"learn-cnb-paketo/tools/cnb/internal/version"

	"github.com/spf13/cobra"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "version information", Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			_ = enc.Encode(version.Get())
		},
	}
}
