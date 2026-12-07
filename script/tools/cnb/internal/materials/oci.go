package materials

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/container"
	"learn-cnb-paketo/tools/cnb/internal/env"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// ociResolver 把远端镜像保存为 OCI archive。
// 不假定系统一定有 skopeo：优先 skopeo，其次 podman。
type ociResolver struct{}

func (ociResolver) Resolve(ctx context.Context, a *manifest.Asset, opts Options) (artifact, error) {
	src := a.Platform[string(opts.Platform)]
	image, err := normalizeImageRef(src.Image)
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
		tool, err := resolveOCITool()
		if err != nil {
			return artifact{}, err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return artifact{}, err
		}
		if err := pullOCIWith(ctx, tool, image, manifest.ArchOf(opts.Platform), dest); err != nil {
			return artifact{}, err
		}
	}
	sha, size, err := fileDigest(dest)
	if err != nil {
		return artifact{}, err
	}
	return artifact{SHA256: sha, Size: size, Pin: &Pin{SHA256: sha, Size: size}}, nil
}

// normalizeImageRef 只接受 registry 引用；docker:// 前缀会被规范化。
func normalizeImageRef(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty image reference")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid image reference %q: %w", raw, err)
	}
	if u.Scheme == "" {
		return raw, nil
	}
	if u.Scheme != "docker" {
		return "", fmt.Errorf("unsupported image transport %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("image reference %q has no registry host", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("image reference %q must not contain query or fragment", raw)
	}
	return u.Host + u.Path, nil
}

// resolveOCITool 解析可用的 OCI 工具：CNB_OCI_TOOL 优先，其次探测。
func resolveOCITool() (string, error) {
	if tool := os.Getenv(env.OCITool); tool != "" {
		if !isKnownOCITool(tool) {
			return "", fmt.Errorf("unsupported %s=%q", env.OCITool, tool)
		}
		if _, err := exec.LookPath(tool); err != nil {
			return "", fmt.Errorf("%s=%q not found in PATH", env.OCITool, tool)
		}
		return tool, nil
	}
	for _, tool := range []string{OCIToolSkopeo, OCIToolPodman} {
		if _, err := exec.LookPath(tool); err == nil {
			return tool, nil
		}
	}
	return "", fmt.Errorf("no OCI tool found: install skopeo or podman, or set %s", env.OCITool)
}

func isKnownOCITool(tool string) bool {
	return tool == OCIToolSkopeo || tool == OCIToolPodman
}

// pullOCIWith 按工具类型分派。
func pullOCIWith(ctx context.Context, tool, image, arch, dest string) error {
	switch tool {
	case OCIToolSkopeo:
		return copyWithSkopeo(ctx, image, arch, dest)
	case OCIToolPodman:
		return copyWithPodman(ctx, image, arch, dest)
	default:
		return fmt.Errorf("unsupported OCI tool %q", tool)
	}
}

func copyWithSkopeo(ctx context.Context, image, arch, dest string) error {
	cmd := exec.CommandContext(ctx, OCIToolSkopeo, "copy", "--override-arch", arch,
		"docker://"+image, "oci-archive:"+dest)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("skopeo copy: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyWithPodman(ctx context.Context, image, arch, dest string) error {
	cmd := exec.CommandContext(ctx, OCIToolPodman, "pull", "--arch", arch, image)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("podman pull: %w: %s", err, strings.TrimSpace(string(out)))
	}
	cmd = exec.CommandContext(ctx, OCIToolPodman, "save", "--format", container.FormatOCIArchive, "-o", dest, image)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("podman save: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
