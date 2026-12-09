package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/materials"
	"learn-cnb-paketo/tools/cnb/internal/materials/transport"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/workspace"
)

// newLockCmd generates or refreshes assets.manifest.toml.
func newLockCmd() *cobra.Command {
	var (
		jobs    int
		proxy   string
		timeout time.Duration
		retries int
	)
	cmd := &cobra.Command{
		Use:   "lock [ids...]",
		Short: "generate or refresh assets.manifest.toml (download and hash)",
		RunE: func(cmd *cobra.Command, ids []string) error {
			ctx, err := workspace.Open(workspace.Options{
				Repo: opts.repo, ManifestPath: opts.manifestPath, Bundle: opts.bundle, Platform: manifest.Platform(opts.platform),
			})
			if err != nil {
				return failExecution(err)
			}
			platform, err := ctx.RequirePlatform()
			if err != nil {
				return failExecution(err)
			}
			fetch := transport.Config{
				Proxy:     proxy,
				Timeout:   timeout,
				Retries:   retries,
				UserAgent: "cnb-materials/1",
			}
			if err := materials.Generate(ctx.Manifest, ctx.Lock, ids, materials.Options{
				BundleDir:    ctx.Bundle,
				ManifestPath: ctx.ManifestPath,
				Platform:     platform,
				Manifest:     ctx.Manifest,
				Lock:         ctx.Lock,
				LockPath:     ctx.LockPath,
				ManifestHash: ctx.ManifestHash,
				Fetch:        fetch,
				Jobs:         jobs,
			}); err != nil {
				return failExecution(err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "  ✓ %s\n", ctx.LockPath)
			return nil
		},
	}
	cmd.Flags().IntVar(&jobs, "jobs", 4, "parallel downloads")
	cmd.Flags().StringVar(&proxy, "proxy", "", "explicit HTTP proxy (defaults to HTTPS_PROXY/HTTP_PROXY)")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "per-asset download timeout (default 2m)")
	cmd.Flags().IntVar(&retries, "retries", 0, "max attempts for retryable errors (default 3)")
	return cmd
}
