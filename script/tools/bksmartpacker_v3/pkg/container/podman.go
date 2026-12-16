package container

import "context"

type podman struct{ base }

func (p *podman) Save(ctx context.Context, o SaveOptions) error {
	format := o.Format
	if format == "" {
		format = FormatOCIArchive
	}
	args := make([]string, 0, 5+len(o.Images))
	args = append(args, "save", "--format", format, "-o", o.Archive)
	args = append(args, o.Images...)
	_, err := p.run(ctx, nil, args...)
	return err
}

func (p *podman) Import(ctx context.Context, o ImportOptions) error {
	args := []string{"import"}
	for _, change := range importChanges(o.Labels) {
		args = append(args, "-c", change)
	}
	if o.Platform != "" {
		osName, arch := SplitPlatform(o.Platform)
		args = append(args, "--os", osName, "--arch", arch)
	}
	args = append(args, "-", o.Image)
	_, err := p.run(ctx, o.Stdin, args...)
	return err
}
