package container

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// OCI 工具名。
const (
	// OCIToolSkopeo 是 skopeo。
	OCIToolSkopeo = "skopeo"
	// OCIToolPodman 是 podman。
	OCIToolPodman = "podman"
)

// OCITool 描述一个能把远端镜像取回本地的工具。
// 协议层（OCI 镜像引用与归档格式）的解释在此，调用方只给镜像与目标路径。
type OCITool struct {
	// Name 是工具名。
	Name string
	// Cmd 是执行入口。
	Cmd Cmd
}

// NewOCITool 按优先级选择 OCI 工具：显式指定 > 环境变量 > 探测（skopeo 优先）。
func NewOCITool(requested string) (OCITool, error) {
	if requested == "" {
		requested = os.Getenv(protocol.OCITool)
	}
	if requested != "" {
		if !isKnownOCITool(requested) {
			return OCITool{}, fmt.Errorf("unsupported OCI tool %q", requested)
		}
		if _, err := exec.LookPath(requested); err != nil {
			return OCITool{}, fmt.Errorf("%s=%q not found in PATH", protocol.OCITool, requested)
		}
		return OCITool{Name: requested, Cmd: Cmd{Bin: requested}}, nil
	}
	for _, name := range []string{OCIToolSkopeo, OCIToolPodman} {
		if _, err := exec.LookPath(name); err == nil {
			return OCITool{Name: name, Cmd: Cmd{Bin: name}}, nil
		}
	}
	return OCITool{}, fmt.Errorf("no OCI tool found: install skopeo or podman, or set %s", protocol.OCITool)
}

// isKnownOCITool 判断工具名是否受支持。
func isKnownOCITool(tool string) bool {
	return tool == OCIToolSkopeo || tool == OCIToolPodman
}

// Pull 取回远端镜像并存为 OCI 归档。
// image 是规范化后的 registry 引用（host/path），arch 为目标架构。
func (t OCITool) Pull(ctx context.Context, image, arch, dest string) error {
	switch t.Name {
	case OCIToolSkopeo:
		return t.pullWithSkopeo(ctx, image, arch, dest)
	case OCIToolPodman:
		return t.pullWithPodman(ctx, image, arch, dest)
	default:
		return fmt.Errorf("unsupported OCI tool %q", t.Name)
	}
}

// pullWithSkopeo 用 skopeo copy 直接写出 OCI 归档。
func (t OCITool) pullWithSkopeo(ctx context.Context, image, arch, dest string) error {
	_, err := t.Cmd.Run(ctx, "copy", "--override-arch", arch,
		DockerTransport+image, OCIArchiveTransport+dest)
	if err != nil {
		return fmt.Errorf("skopeo copy: %w", err)
	}
	return nil
}

// pullWithPodman 用 podman pull + podman save 写出 OCI 归档。
func (t OCITool) pullWithPodman(ctx context.Context, image, arch, dest string) error {
	if _, err := t.Cmd.Run(ctx, "pull", "--arch", arch, image); err != nil {
		return fmt.Errorf("podman pull: %w", err)
	}
	if _, err := t.Cmd.Run(ctx, "save", "--format", FormatOCIArchive, "-o", dest, image); err != nil {
		return fmt.Errorf("podman save: %w", err)
	}
	return nil
}
