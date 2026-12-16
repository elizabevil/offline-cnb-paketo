package container

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"bksmartpacker/pkg/model"
)

// base 持有 CLI 二进制、socket 与后端类型，并实现公共命令。
type base struct {
	cmd     Cmd
	socket  string
	backend Backend
}

func newBase(backend Backend, binary, socket string) base {
	return base{cmd: Cmd{Bin: binary}, socket: socket, backend: backend}
}

func (b base) Name() string { return string(b.backend) }

func (b base) connectionArgs() []string {
	if b.socket == "" {
		return nil
	}
	if b.backend == BackendDocker {
		return []string{"-H", UnixSocketURL(b.socket)}
	}
	return []string{"--url", UnixSocketURL(b.socket)}
}

func (b base) run(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	return b.cmd.RunWithInput(ctx, stdin, append(b.connectionArgs(), args...)...)
}

// stream 用于长任务：把容器输出直接透传给终端。
func (b base) stream(ctx context.Context, stdin io.Reader, args ...string) error {
	return b.cmd.RunStream(ctx, stdin, os.Stdout, os.Stderr, append(b.connectionArgs(), args...)...)
}

func (b base) Run(ctx context.Context, o RunOptions) error {
	args := []string{"run"}
	if o.Detach {
		args = append(args, "-d")
	}
	if o.AutoRemove {
		args = append(args, "--rm")
	}
	if o.Name != "" {
		args = append(args, "--name", o.Name)
	}
	if o.Privileged {
		args = append(args, "--privileged")
	}
	if o.Platform.Valid() {
		args = append(args, "--platform", o.Platform.Slash())
	}
	if o.User != "" {
		args = append(args, "--user", o.User)
	}
	if o.Userns != "" {
		args = append(args, "--userns", o.Userns)
	}
	if o.Network != "" {
		args = append(args, "--network", o.Network)
	}
	for _, m := range o.Mounts {
		args = append(args, "--mount", m.spec())
	}
	for _, e := range o.Env {
		args = append(args, "-e", e)
	}
	args = append(args, o.ExtraArgs...)
	args = append(args, o.Image)
	args = append(args, o.Command...)
	return b.stream(ctx, o.Stdin, args...)
}

func (b base) Remove(ctx context.Context, name string) error {
	_, err := b.run(ctx, nil, "rm", "-f", name)
	return err
}

func (b base) LoadAs(ctx context.Context, archive, reference string) error {
	if _, err := b.run(ctx, nil, "load", "-i", archive); err != nil {
		return err
	}
	if reference == "" {
		return nil
	}
	ok, err := b.ImageExists(ctx, reference)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("archive did not load expected image %s", reference)
	}
	return nil
}

func (b base) ImageExists(ctx context.Context, reference string) (bool, error) {
	if _, err := b.run(ctx, nil, "image", "inspect", reference); err != nil {
		//nolint:nilerr // 探测存在性：查不到即不存在（不是错误）
		return false, nil
	}
	return true, nil
}

// importChanges 返回 import 的 --change 参数：ENV / WORKDIR + OCI label（按名字排序）。
func importChanges(labels map[string]string) []string {
	changes := []string{"ENV HOME=/app", "WORKDIR /app"}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		changes = append(changes, fmt.Sprintf("LABEL %s=%s", k, labels[k]))
	}
	return changes
}

// ImageInspect 返回本地镜像的平台与 label。
func (b base) ImageInspect(ctx context.Context, reference string) (ImageInspect, error) {
	out, err := b.Output(ctx, "image", "inspect", reference)
	if err != nil {
		return ImageInspect{}, err
	}
	return parseImageInspect(out), nil
}

// ImageInspect 是 `image inspect` 的结果。
type ImageInspect struct {
	Platform model.Platform
	Labels   map[string]string
	Env      map[string]string
}

// imageInspect 是 `image inspect` 元素的公共字段。
type imageInspect struct {
	Os           string            `json:"Os"`
	Architecture string            `json:"Architecture"`
	Size         int64             `json:"Size"`
	ManifestType string            `json:"ManifestType"`
	Labels       map[string]string `json:"Labels"`
	Env          []string          `json:"Env"`
	Manifests    []struct {
		Platform struct {
			OS   string `json:"os"`
			Arch string `json:"architecture"`
		} `json:"platform"`
	} `json:"Manifests"`
	RootFS struct {
		Layers []string `json:"Layers"`
	} `json:"RootFS"`
}

// parseImageInspect 从 `image inspect` 的 JSON 里取平台与 label。
func parseImageInspect(out string) ImageInspect {
	var items []imageInspect
	if err := json.Unmarshal([]byte(out), &items); err != nil || len(items) == 0 {
		return ImageInspect{}
	}
	item := items[0]
	return ImageInspect{
		Platform: item.platform(),
		Labels:   item.Labels,
		Env:      parseImageEnv(item.Env),
	}
}

// parseImageEnv 把 inspect 的 Env 数组（KEY=VALUE）转成 map。
func parseImageEnv(envs []string) map[string]string {
	if len(envs) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, entry := range envs {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			out[key] = value
		}
	}
	return out
}

// platform 取镜像的平台。
// 多架构清单没有单一平台：podman 从 Manifests[].platform 取，
// docker 靠 Size<0 且 RootFS.Layers 为空识别。多个架构时不做猜测，返回空平台。
func (i imageInspect) platform() model.Platform {
	if isManifestList(i) {
		if len(i.Manifests) == 1 {
			p := i.Manifests[0].Platform
			return model.Platform{OS: p.OS, Arch: p.Arch}
		}
		return model.Platform{}
	}
	return model.Platform{OS: i.Os, Arch: i.Architecture}
}

// isManifestList 判断 inspect 元素是不是多架构清单。
func isManifestList(item imageInspect) bool {
	if strings.Contains(item.ManifestType, "image.index") || strings.Contains(item.ManifestType, "manifest.list") {
		return true
	}
	// docker 对清单镜像的 inspect 没有 Manifests：Size 为 -1、RootFS.Layers 为空
	return item.Size < 0 && len(item.RootFS.Layers) == 0
}

func (b base) Tag(ctx context.Context, source, target string) error {
	_, err := b.run(ctx, nil, "image", "tag", source, target)
	return err
}

func (b base) Images(ctx context.Context) ([]string, error) {
	out, err := b.Output(ctx, "images", "--format", "{{.ID}}")
	if err != nil {
		return nil, err
	}
	return splitLines(out), nil
}

func (b base) Output(ctx context.Context, args ...string) (string, error) {
	res, err := b.run(ctx, nil, args...)
	return string(res.Stdout), err
}

func (b base) VolumeExists(ctx context.Context, name string) (bool, error) {
	_, err := b.run(ctx, nil, "volume", "inspect", name)
	if err != nil {
		//nolint:nilerr // 探测存在性：查不到即不存在（不是错误）
		return false, nil
	}
	return true, nil
}

func (b base) VolumeCreate(ctx context.Context, name string) error {
	_, err := b.run(ctx, nil, "volume", "create", name)
	return err
}

func (b base) Logs(ctx context.Context, name string) error {
	out, err := b.Output(ctx, "logs", "--tail", "50", name)
	if out != "" {
		fmt.Fprint(os.Stderr, out)
	}
	return err
}

func splitLines(s string) []string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		if v := strings.TrimSpace(line); v != "" {
			out = append(out, v)
		}
	}
	return out
}
