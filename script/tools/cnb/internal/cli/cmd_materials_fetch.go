package cli

import (
	"learn-cnb-paketo/tools/cnb/internal/log"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/materials"
	"learn-cnb-paketo/tools/cnb/internal/materials/transport"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/workspace"
)

// newMaterialsFetchCmd downloads, unpacks, and writes markers.
func newMaterialsFetchCmd() *cobra.Command {
	var (
		offline bool
		check   bool
		jobs    int
		proxy   string
		timeout time.Duration
		retries int
		headers []string
	)
	cmd := &cobra.Command{
		Use:   "fetch [ids...]",
		Short: "download, verify and extract materials",
		RunE: func(_ *cobra.Command, ids []string) error {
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
				Headers:   parseHeaders(headers),
				UserAgent: "cnb-materials/1",
			}
			results, err := materials.Sync(ctx.Manifest, ids, materials.Options{
				BundleDir:    ctx.Bundle,
				ManifestPath: ctx.ManifestPath,
				Manifest:     ctx.Manifest,
				Lock:         ctx.Lock,
				LockPath:     ctx.LockPath,
				ManifestHash: ctx.ManifestHash,
				Platform:     platform,
				Fetch:        fetch,
				Jobs:         jobs,
				Offline:      offline,
				Check:        check,
			})
			for _, r := range results {
				log.Info("material", "ref", r.Ref, "action", r.Action.String())
			}
			if err != nil {
				return failExecution(err)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&offline, "offline", false, "verify only, never download")
	cmd.Flags().BoolVar(&check, "check", false, "verify only")
	cmd.Flags().IntVar(&jobs, "jobs", 4, "parallel downloads")
	cmd.Flags().StringVar(&proxy, "proxy", "", "explicit HTTP proxy (defaults to HTTPS_PROXY/HTTP_PROXY)")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "per-asset download timeout (default 2m)")
	cmd.Flags().IntVar(&retries, "retries", 0, "max attempts for retryable errors (default 3)")
	cmd.Flags().StringArrayVar(&headers, "header", nil, "extra request headers as K=V (repeatable)")
	return cmd
}

// parseHeaders turns K=V entries into a map.
func parseHeaders(items []string) map[string]string {
	if len(items) == 0 {
		return nil
	}
	out := make(map[string]string, len(items))
	for _, item := range items {
		if k, v, ok := strings.Cut(item, "="); ok {
			out[k] = v
		}
	}
	return out
}
