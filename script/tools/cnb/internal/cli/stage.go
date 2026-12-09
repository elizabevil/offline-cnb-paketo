package cli

import (
	"learn-cnb-paketo/tools/cnb/internal/log"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
	"learn-cnb-paketo/tools/cnb/internal/workspace"
)

// newStageCmd stages a local build artifact as a material (copy + pin sha256).
func newStageCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stage <id[@version]>",
		Short: "stage [asset.local] build output into the bundle and pin its hash",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ctx, err := workspace.Open(workspace.Options{
				Repo: opts.repo, LockPath: opts.lockPath, Bundle: opts.bundle, Platform: manifest.Platform(opts.platform),
			})
			if err != nil {
				return &exitError{code: 1, msg: err.Error()}
			}
			l := ctx.Lock
			a, err := manifest.Find(l, args[0])
			if err != nil {
				return &exitError{code: 1, msg: err.Error()}
			}
			platform, err := ctx.RequirePlatform()
			if err != nil {
				return &exitError{code: 1, msg: err.Error()}
			}
			if !a.IsLocal(manifest.Platform(platform)) {
				return &exitError{code: 2, msg: a.Ref() + " is not a local material (missing [asset.local])"}
			}
			root, err := resolveRepo()
			if err != nil {
				return err
			}
			srcTpl := a.Platform[string(platform)].Source
			if srcTpl == "" {
				return &exitError{code: 2, msg: a.Ref() + " has no source for platform " + string(platform)}
			}
			src := filepath.Join(root, srcTpl)
			if _, err := os.Stat(src); err != nil {
				return &exitError{code: 1, msg: "build output not found: " + src}
			}
			name := a.Unpack.Expect[0]
			bundleDir := opts.bundle
			if bundleDir == "" {
				bundleDir = "bundle"
			}
			dst := filepath.Join(protocol.ExtractedDir(filepath.Join(root, bundleDir), string(platform), a.Dir()), name)
			if err := os.MkdirAll(filepath.Dir(dst), fsutil.DirMode); err != nil {
				return err
			}
			if err := fsutil.CopyExec(src, dst); err != nil {
				return err
			}
			sum, err := fsutil.SHA256(dst)
			if err != nil {
				return err
			}
			ctx.LockFile.Set(a, string(platform), manifest.LockedSource{SHA256: sum})
			ctx.LockFile.Manifest.SHA256 = ctx.ManifestHash
			if err := manifest.SaveLockFile(ctx.LockFilePath, ctx.LockFile); err != nil {
				return &exitError{code: 1, msg: err.Error()}
			}
			changed := true
			log.Info("published", "ref", a.Ref(), "dest", dst)
			if changed {
				log.Info("pinned local sha256", "ref", a.Ref(), "sha256", sum)
			}
			return nil
		},
	}
}
