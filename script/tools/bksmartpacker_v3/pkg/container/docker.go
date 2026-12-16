package container

import (
	"context"
	"fmt"
)

type docker struct{ base }

func (d *docker) Save(ctx context.Context, o SaveOptions) error {
	if o.Format != "" && o.Format != FormatDockerArchive {
		return fmt.Errorf("docker supports only docker-archive, got %q", o.Format)
	}
	args := make([]string, 0, 3+len(o.Images))
	args = append(args, "save", "-o", o.Archive)
	args = append(args, o.Images...)
	_, err := d.run(ctx, nil, args...)
	return err
}

func (d *docker) Import(ctx context.Context, o ImportOptions) error {
	args := []string{"import"}
	for _, change := range importChanges(o.Labels) {
		args = append(args, "-c", change)
	}
	if o.Platform != "" {
		args = append(args, "--platform", PlatformSlash(o.Platform))
	}
	args = append(args, "-", o.Image)
	_, err := d.run(ctx, o.Stdin, args...)
	return err
}
