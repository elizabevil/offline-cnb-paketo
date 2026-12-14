package container

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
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
	if o.Platform != "" {
		args = append(args, "--platform", o.Platform)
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
