package container

import (
	"context"
	"errors"
	"strings"
	"time"
)

type podman struct{ cmd Cmd }

func newPodman(timeout time.Duration) *podman { return &podman{cmd: base(CLIPodman, timeout)} }

func (p *podman) Name() string { return CLIPodman }

func (p *podman) Load(ctx context.Context, archive string) error {
	_, err := p.cmd.Run(ctx, "load", "-i", archive)
	return err
}

func (p *podman) Save(ctx context.Context, images []string, archive, format string) error {
	args := []string{"save"}
	if format != "" {
		args = append(args, "--format", format)
	} else {
		args = append(args, "--format", FormatOCIArchive)
	}
	args = append(args, "-o", archive)
	args = append(args, images...)
	_, err := p.cmd.Run(ctx, args...)
	return err
}

func (p *podman) Exists(ctx context.Context, image string) (bool, error) {
	_, err := p.cmd.Run(ctx, "image", "exists", image)
	if err == nil {
		return true, nil
	}
	var ee *ExitError
	if errors.As(err, &ee) && ee.Code == 1 {
		return false, nil
	}
	return false, err
}

func (p *podman) Inspect(ctx context.Context, image string) ([]byte, error) {
	res, err := p.cmd.Run(ctx, "inspect", "--format", "json", image)
	return res.Stdout, err
}

func (p *podman) Run(ctx context.Context, o RunOptions) error {
	args := []string{"run"}
	if o.Detach {
		args = append(args, "-d")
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
	if o.Userns != "" {
		args = append(args, "--userns", o.Userns)
	}
	for _, m := range o.Mounts {
		v := m.Source + ":" + m.Target
		if m.ReadOnly {
			v += ":ro"
		}
		args = append(args, "-v", v)
	}
	for _, e := range o.Env {
		args = append(args, "-e", e)
	}
	args = append(args, o.Image)
	args = append(args, o.Command...)
	_, err := p.cmd.Run(ctx, args...)
	return err
}

func (p *podman) Remove(ctx context.Context, name string) error {
	_, err := p.cmd.Run(ctx, "rm", "-f", name)
	return err
}

func (p *podman) Logs(ctx context.Context, name string) ([]byte, error) {
	res, err := p.cmd.Run(ctx, "logs", name)
	return res.Stdout, err
}

func (p *podman) Build(ctx context.Context, o BuildOptions) error {
	args := append([]string{commandBuild}, buildArgs(o)...)
	ctxDir := o.Context
	if ctxDir == "" {
		ctxDir = "."
	}
	args = append(args, ctxDir)
	_, err := p.cmd.Run(ctx, args...)
	return err
}

func (p *podman) Push(ctx context.Context, image string) error {
	_, err := p.cmd.Run(ctx, "push", image)
	return err
}

func pushRef(name string) string {
	if strings.Contains(name, "://") {
		return name
	}
	return DockerTransport + name
}

func (p *podman) Manifest(ctx context.Context, o ManifestOptions) error {
	if o.Name == "" || len(o.Images) == 0 {
		return errors.New("podman manifest: name and images required")
	}
	// manifest 可能不存在，删除失败不影响后续创建。
	_, _ = p.cmd.Run(ctx, "manifest", "rm", o.Name)
	if _, err := p.cmd.Run(ctx, "manifest", "create", o.Name); err != nil {
		return err
	}
	for _, img := range o.Images {
		if _, err := p.cmd.Run(ctx, "manifest", "add", o.Name, img); err != nil {
			return err
		}
	}
	if o.Push {
		if _, err := p.cmd.Run(ctx, "manifest", "push", o.Name, pushRef(o.Name)); err != nil {
			return err
		}
	}
	return nil
}
