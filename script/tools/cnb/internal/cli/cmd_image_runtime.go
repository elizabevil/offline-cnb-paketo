package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"learn-cnb-paketo/tools/cnb/internal/container"
	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/plan"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

func imageRuntime(cli string, timeout time.Duration) (*container.Client, error) {
	return container.New(cli, timeout)
}

func newImageLoadCmd() *cobra.Command {
	var cli, archive string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "load",
		Short: "load an image archive",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			if err := r.Load(cmd.Context(), archive); err != nil {
				return failExecution(err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "loaded %s via %s\n", archive, r.Name())
			return nil
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&archive, container.FlagArchive, "", "image archive path")
	cmd.Flags().DurationVar(&timeout, "timeout", plan.DefaultTimeout, "command timeout")
	return cmd
}

func newImageSaveCmd() *cobra.Command {
	var cli, archive, format string
	var images []string
	var timeout time.Duration
	var checksum bool
	cmd := &cobra.Command{
		Use:   "save",
		Short: "save one or more images to an archive",
		// Images are positional arguments, like podman/docker save; --image still works.
		RunE: func(cmd *cobra.Command, args []string) error {
			images = append(images, args...)
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			if archive == "" {
				return &exitError{code: ExitUsage, msg: "--archive is required"}
			}
			if err := os.MkdirAll(filepath.Dir(archive), fsutil.DirMode); err != nil {
				return failExecution(err)
			}
			if err := r.Save(cmd.Context(), images, archive, format); err != nil {
				return failExecution(err)
			}
			if !checksum {
				return nil
			}
			sum, err := writeChecksum(archive)
			if err != nil {
				return failExecution(err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", sum, filepath.Base(archive))
			return nil
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringArrayVar(&images, container.FlagImage, nil, "image reference (repeatable)")
	cmd.Flags().StringVar(&archive, container.FlagArchive, "", "output archive")
	cmd.Flags().StringVar(&format, container.FlagFormat, "", container.FormatOCIArchive+" | "+container.FormatDockerArchive+" (default: runtime native)")
	cmd.Flags().BoolVar(&checksum, container.FlagChecksum, false, "write <archive>.sha256 in sha256sum format")
	cmd.Flags().DurationVar(&timeout, "timeout", plan.DefaultTimeout, "command timeout")
	return cmd
}

// writeChecksum writes "<sha256>  <basename>" to <archive>.sha256, the format
// sha256sum -c expects (and the one archives are shipped with).
func writeChecksum(archive string) (string, error) {
	sum, err := fsutil.SHA256(archive)
	if err != nil {
		return "", errs.Wrap("hash archive", err)
	}
	line := sum + "  " + filepath.Base(archive) + "\n"
	if err := os.WriteFile(protocol.ChecksumPath(archive), []byte(line), fsutil.FileMode); err != nil {
		return "", errs.Wrap("write checksum", err)
	}
	return sum, nil
}

func newImageExistsCmd() *cobra.Command {
	var cli, image string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "exists",
		Short: "check whether an image exists",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			ok, err := r.Exists(cmd.Context(), image)
			if err != nil {
				return failExecution(err)
			}
			if !ok {
				return &exitError{code: 1}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&image, container.FlagImage, "", "image reference")
	cmd.Flags().DurationVar(&timeout, "timeout", container.ShortTimeout, "command timeout")
	return cmd
}

func newImageRunCmd() *cobra.Command {
	var cli, image, name, platform, userns string
	var privileged, detach bool
	var mounts, envs, args []string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "run",
		Short: "run a container",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			var ms []container.Mount
			for _, raw := range mounts {
				parts := strings.Split(raw, ":")
				if len(parts) < 2 {
					return failExecution(fmt.Errorf("invalid mount %q", raw))
				}
				m := container.Mount{Source: parts[0], Target: parts[1]}
				if len(parts) > 2 && parts[2] == "ro" {
					m.ReadOnly = true
				}
				ms = append(ms, m)
			}
			err = r.Run(cmd.Context(), container.RunOptions{
				Image: image, Name: name, Platform: platform, Privileged: privileged,
				Detach: detach, Userns: userns, Mounts: ms, Env: envs, Command: args,
			})
			if err != nil {
				return failExecution(err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&image, container.FlagImage, "", "image reference")
	cmd.Flags().StringVar(&name, "name", "", "container name")
	cmd.Flags().StringVar(&platform, container.FlagPlatform, "", "linux/amd64 | linux/arm64")
	cmd.Flags().StringVar(&userns, "userns", "", "podman userns mode")
	cmd.Flags().BoolVar(&privileged, "privileged", false, "privileged container")
	cmd.Flags().BoolVarP(&detach, "detach", "d", false, "detached")
	cmd.Flags().StringArrayVar(&mounts, "mount", nil, "source:target[:ro]")
	cmd.Flags().StringArrayVar(&envs, "env", nil, "KEY=VALUE")
	cmd.Flags().StringArrayVar(&args, "arg", nil, "container command argument")
	cmd.Flags().DurationVar(&timeout, "timeout", plan.DefaultTimeout, "command timeout")
	return cmd
}

func newImageRmCmd() *cobra.Command {
	var cli, name string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "rm",
		Short: "remove a container",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			return failExecution(r.Remove(cmd.Context(), name))
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&name, "name", "", "container name")
	cmd.Flags().DurationVar(&timeout, "timeout", container.ShortTimeout, "command timeout")
	return cmd
}

func newImageLogsCmd() *cobra.Command {
	var cli, name string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "print container logs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			out, err := r.Logs(cmd.Context(), name)
			if len(out) > 0 {
				fmt.Fprint(cmd.OutOrStdout(), string(out))
			}
			return failExecution(err)
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&name, "name", "", "container name")
	cmd.Flags().DurationVar(&timeout, "timeout", container.ShortTimeout, "command timeout")
	return cmd
}

func newImagePushCmd() *cobra.Command {
	var cli, image string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "push",
		Short: "push an image",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			return failExecution(r.Push(cmd.Context(), image))
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&image, container.FlagImage, "", "image reference")
	cmd.Flags().DurationVar(&timeout, "timeout", container.PushTimeout, "command timeout")
	return cmd
}

func newImageManifestCmd() *cobra.Command {
	var cli, name string
	var images, platforms []string
	var push bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "manifest",
		Short: "create a multi-arch manifest",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := imageRuntime(cli, timeout)
			if err != nil {
				return failExecution(err)
			}
			return failExecution(r.Manifest(cmd.Context(), container.ManifestOptions{
				Name: name, Images: images, Platforms: platforms, Push: push,
			}))
		},
	}
	cmd.Flags().StringVar(&cli, container.FlagCLI, container.CLIAuto, "podman | docker | auto")
	cmd.Flags().StringVar(&name, "name", "", "manifest name")
	cmd.Flags().StringArrayVar(&images, "image", nil, "image reference")
	cmd.Flags().StringArrayVar(&platforms, "platform", nil, "linux/amd64 | linux/arm64")
	cmd.Flags().BoolVar(&push, "push", false, "push after create")
	cmd.Flags().DurationVar(&timeout, "timeout", container.PushTimeout, "command timeout")
	return cmd
}
