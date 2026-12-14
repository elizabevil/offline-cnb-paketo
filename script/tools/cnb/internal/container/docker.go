package container

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type docker struct{ cmd Cmd }

func newDocker(timeout time.Duration) *docker { return &docker{cmd: base(CLIDocker, timeout)} }

func (d *docker) Name() string { return CLIDocker }

func (d *docker) Load(ctx context.Context, archive string) error {
	_, err := d.cmd.Run(ctx, "load", "-i", archive)
	return err
}

func (d *docker) Save(ctx context.Context, images []string, archive, format string) error {
	if format != "" && format != FormatDockerArchive {
		return fmt.Errorf("docker supports only docker-archive, got %q", format)
	}
	args := make([]string, 0, 3+len(images))
	args = append(args, "save", "-o", archive)
	args = append(args, images...)
	_, err := d.cmd.Run(ctx, args...)
	return err
}

func (d *docker) Exists(ctx context.Context, image string) (bool, error) {
	_, err := d.cmd.Run(ctx, "image", "inspect", image)
	if err == nil {
		return true, nil
	}
	var ee *ExitError
	if errors.As(err, &ee) && ee.Code == 1 {
		return false, nil
	}
	return false, err
}

func (d *docker) Inspect(ctx context.Context, image string) ([]byte, error) {
	res, err := d.cmd.Run(ctx, "inspect", "--format", "{{json .}}", image)
	return res.Stdout, err
}

func (d *docker) Run(ctx context.Context, o RunOptions) error {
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
	_, err := d.cmd.Run(ctx, args...)
	return err
}

func (d *docker) Remove(ctx context.Context, name string) error {
	_, err := d.cmd.Run(ctx, "rm", "-f", name)
	return err
}

func (d *docker) Logs(ctx context.Context, name string) ([]byte, error) {
	res, err := d.cmd.Run(ctx, "logs", name)
	return res.Stdout, err
}

func (d *docker) Build(ctx context.Context, o BuildOptions) error {
	args := append([]string{commandBuildx, commandBuild}, buildArgs(o)...)
	args = append(args, flagLoad)
	ctxDir := o.Context
	if ctxDir == "" {
		ctxDir = "."
	}
	args = append(args, ctxDir)
	_, err := d.cmd.Run(ctx, args...)
	return err
}

func (d *docker) Push(ctx context.Context, image string) error {
	_, err := d.cmd.Run(ctx, "push", image)
	return err
}

func (d *docker) Manifest(ctx context.Context, o ManifestOptions) error {
	if o.Name == "" || len(o.Images) == 0 {
		return errors.New("docker manifest: name and images required")
	}
	args := []string{"buildx", "imagetools", "create", "-t", o.Name}
	if o.Push {
		args = append(args, "--push")
	}
	args = append(args, o.Images...)
	_, err := d.cmd.Run(ctx, args...)
	return err
}
