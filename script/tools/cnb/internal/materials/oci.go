package materials

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/container"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/imagefmt"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// ociResolver 把远端镜像保存为 OCI archive。
// 不假定系统一定有 skopeo：优先 skopeo，其次 podman。
type ociResolver struct{}

func (ociResolver) Resolve(ctx context.Context, a *manifest.Asset, opts Options) (artifact, error) {
	src := a.Platform[string(opts.Platform)]
	image, err := imagefmt.NormalizeImageRef(src.Image)
	if err != nil {
		return artifact{}, fmt.Errorf("%s: %w", a.Ref(), err)
	}
	dest := archivePath(opts.BundleDir, opts.Platform, a)
	if opts.Offline {
		if _, err := os.Stat(dest); err != nil {
			return artifact{}, fmt.Errorf("%s: offline and archive missing", a.Ref())
		}
	}
	if !opts.Check {
		tool, err := container.NewOCITool("")
		if err != nil {
			return artifact{}, err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return artifact{}, err
		}
		if err := tool.Pull(ctx, image, opts.Platform.Arch(), dest); err != nil {
			return artifact{}, err
		}
	}
	sha, size, err := fsutil.SHA256Size(dest)
	if err != nil {
		return artifact{}, err
	}
	return artifact{SHA256: sha, Size: size, Pin: &Pin{SHA256: sha, Size: size}}, nil
}
