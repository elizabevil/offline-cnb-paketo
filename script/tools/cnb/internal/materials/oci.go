package materials

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/container"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/imagefmt"
)

// ociResolver 把远端镜像保存为 OCI archive。
// 不假定系统一定有 skopeo：优先 skopeo，其次 podman。
type ociResolver struct{}

func (ociResolver) Resolve(ctx context.Context, m Material) (artifact, error) {
	src := m.Asset.Platform[string(m.Platform())]
	image, err := imagefmt.NormalizeImageRef(src.Image)
	if err != nil {
		return artifact{}, fmt.Errorf("%s: %w", m.Ref(), err)
	}
	dest := m.ArchivePath()
	if m.Opts.Offline {
		ok, err := fsutil.ExistsOrErr(dest)
		if err != nil {
			return artifact{}, err
		}
		if !ok {
			return artifact{}, fmt.Errorf("%s: offline and archive missing", m.Ref())
		}
	}
	if !m.Opts.Check {
		tool, err := container.NewOCITool("")
		if err != nil {
			return artifact{}, err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return artifact{}, err
		}
		if err := tool.Pull(ctx, image, m.Platform().Arch(), dest); err != nil {
			return artifact{}, err
		}
	}
	sha, size, err := fsutil.SHA256Size(dest)
	if err != nil {
		return artifact{}, err
	}
	return artifact{SHA256: sha, Size: size, Pin: &Pin{SHA256: sha, Size: size}}, nil
}
