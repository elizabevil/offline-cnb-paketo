package executors

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/pkg/errors"

	"bksmartpacker/pkg/container"
	"bksmartpacker/pkg/env"
	"bksmartpacker/pkg/log"
)

const (
	sidecarPollInterval = 200 * time.Millisecond
	runtimeVolumePrefix = "cnb-runtime-"
	sidecarRuntimeRoot  = "/cnb/runtime"
)

// sidecarSpec 是 sidecar 的结构化启动定义。
type sidecarSpec struct {
	Name       string
	Image      string
	Network    string
	Mounts     []container.Mount
	Env        []string
	Privileged bool
}

func (s sidecarSpec) runOptions() container.RunOptions {
	return container.RunOptions{
		Image:      s.Image,
		Name:       s.Name,
		Network:    s.Network,
		Privileged: s.Privileged,
		Detach:     true,
		AutoRemove: true,
		Mounts:     s.Mounts,
		Env:        s.Env,
	}
}

// sidecarSpec 只描述 sidecar 需要什么，不关心命令如何拼。
func (e *ContainerExecutor) sidecarSpec(name string) sidecarSpec {
	mounts := []container.Mount{
		{Type: container.MountTypeBind, Source: e.workspace.Host, Target: e.workspace.Container},
	}
	if e.runtime.Cache.Enabled() {
		mounts = append(mounts, container.Mount{
			Type:   "bind",
			Source: e.runtime.Cache.HostPath,
			Target: e.runtime.Cache.ContainerPath,
		})
	}
	mounts = append(mounts, container.Mount{
		Type:   "volume",
		Source: runtimeVolumeName(e.runtime.Inner.Backend),
		Target: sidecarRuntimeRoot,
	})
	return sidecarSpec{
		Name:       name,
		Image:      e.runtime.RuntimeImage,
		Network:    e.runtime.Network,
		Mounts:     mounts,
		Env:        []string{env.RuntimeContainerRoot + "=" + sidecarRuntimeRoot},
		Privileged: true,
	}
}

func (e *ContainerExecutor) startSidecar(ctx context.Context) error {
	if e.runtime.RuntimeImage == "" {
		return errors.New("managed driver requires BKS_RUNTIME_IMAGE when no runtime socket is provided")
	}
	name := buildContainerName(e.plan.AppCode, "runtime")
	if err := e.ensureRuntimeVolume(ctx); err != nil {
		return err
	}
	log.Info("start runtime sidecar", "name", name)
	if err := e.outerCLI().Run(ctx, e.sidecarSpec(name).runOptions()); err != nil {
		return errors.Wrap(err, "failed to start runtime sidecar")
	}
	e.sidecarName = name
	e.sidecarStarted = true
	if err := e.waitSocket(ctx); err != nil {
		e.sidecarLogs(ctx, name)
		e.stopSidecar(ctx)
		return err
	}
	return nil
}

func runtimeVolumeName(backend container.Backend) string {
	return runtimeVolumePrefix + string(backend)
}

func (e *ContainerExecutor) ensureRuntimeVolume(ctx context.Context) error {
	name := runtimeVolumeName(e.runtime.Inner.Backend)
	exists, err := e.outerCLI().VolumeExists(ctx, name)
	if err != nil {
		return errors.Wrapf(err, "failed to inspect runtime volume %s", name)
	}
	if exists {
		return nil
	}
	if err := e.outerCLI().VolumeCreate(ctx, name); err != nil {
		return errors.Wrapf(err, "failed to create runtime volume %s", name)
	}
	return nil
}

func (e *ContainerExecutor) waitSocket(ctx context.Context) error {
	timeout := e.runtime.SidecarTimeout
	if timeout <= 0 {
		timeout = container.DefaultSidecarTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(sidecarPollInterval)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(e.runtime.Inner.Socket); err == nil && e.runtimeHealthy(ctx) {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.Wrap(ctx.Err(), "waiting for managed runtime socket")
		case <-timer.C:
			return fmt.Errorf("managed runtime socket %s not ready after %s", e.runtime.Inner.Socket, timeout)
		case <-ticker.C:
		}
	}
}

func (e *ContainerExecutor) runtimeHealthy(parent context.Context) bool {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	_, err := e.innerCLI().Output(ctx, "info")
	return err == nil
}

func (e *ContainerExecutor) sidecarLogs(ctx context.Context, name string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = e.outerCLI().Logs(ctx, name)
}

func (e *ContainerExecutor) stopSidecar(ctx context.Context) {
	if !e.sidecarStarted || e.sidecarName == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), containerCleanupTimeout)
	defer cancel()
	_ = e.outerCLI().Remove(cleanupCtx, e.sidecarName)
	e.sidecarStarted = false
}
