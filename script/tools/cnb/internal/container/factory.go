package container

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// New 按优先级选择运行时：显式 CLI > CNBX_CONTAINER_CLI > podman > docker。
func New(requested string, timeout time.Duration) (*Client, error) {
	if requested == "" {
		requested = os.Getenv(protocol.ContainerCLI)
	}
	switch requested {
	case CLIPodman:
		return &Client{runtimeBackend: newPodman(timeout)}, nil
	case CLIDocker:
		return &Client{runtimeBackend: newDocker(timeout)}, nil
	case "", CLIAuto:
		for _, name := range []string{CLIPodman, CLIDocker} {
			if _, err := exec.LookPath(name); err == nil {
				if name == CLIPodman {
					return &Client{runtimeBackend: newPodman(timeout)}, nil
				}
				return &Client{runtimeBackend: newDocker(timeout)}, nil
			}
		}
		return nil, errors.New("container: neither podman nor docker found")
	default:
		return nil, fmt.Errorf("container: unknown cli %q", requested)
	}
}

func base(name string, timeout time.Duration) Cmd {
	return Cmd{Bin: name, Timeout: timeout}
}
