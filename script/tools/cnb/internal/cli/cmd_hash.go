package cli

import (
	"learn-cnb-paketo/tools/cnb/internal/materials"

	"github.com/spf13/cobra"
)

func newHashCmd() *cobra.Command {
	return &cobra.Command{
		Use: "hash [ids...]", Short: "compute sha256 from local archives (prints only)",
		RunE: func(_ *cobra.Command, ids []string) error {
			ctx, err := open()
			if err != nil {
				return err
			}
			platform, err := ctx.RequirePlatform()
			if err != nil {
				return err
			}
			suggests, err := materials.Suggestions(ctx.Manifest, ctx.Bundle, platform, ids)
			if err != nil {
				return &exitError{code: 1, msg: err.Error()}
			}
			if !printSuggestions(suggests) {
				return &exitError{code: 1}
			}
			return nil
		},
	}
}
