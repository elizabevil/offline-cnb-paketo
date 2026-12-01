// Package container 统一 podman/docker 的镜像与容器操作。
package container

import (
	"context"
	"strconv"
)

// Client 包装具体的 podman/docker 实现。
type Client struct{ runtimeBackend }

// runtimeBackend 是内部实现接口，不作为导出契约。
type runtimeBackend interface {
	Name() string
	Load(ctx context.Context, archive string) error
	Save(ctx context.Context, images []string, archive, format string) error
	Exists(ctx context.Context, image string) (bool, error)
	Inspect(ctx context.Context, image string) ([]byte, error)
	Run(ctx context.Context, opts RunOptions) error
	Remove(ctx context.Context, name string) error
	Logs(ctx context.Context, name string) ([]byte, error)
	Push(ctx context.Context, image string) error
	Build(ctx context.Context, opts BuildOptions) error
	Manifest(ctx context.Context, opts ManifestOptions) error
}

// Mount 是容器挂载。
type Mount struct {
	Source   string
	Target   string
	ReadOnly bool
}

// RunOptions 描述一次容器启动。
type RunOptions struct {
	Image      string
	Name       string
	Platform   string
	Privileged bool
	Detach     bool
	Userns     string
	Mounts     []Mount
	Env        []string
	Command    []string
}

// BuildOptions 描述一次镜像构建。
type BuildOptions struct {
	File          string
	Tags          []string
	Platform      string
	BuildArgs     []string
	BuildContexts map[string]string
	Context       string
}

// ManifestOptions 描述多架构 manifest。
type ManifestOptions struct {
	Name      string
	Images    []string
	Platforms []string
	Push      bool
}

// ExitError 保留 CLI 退出码与 stderr。
type ExitError struct {
	CLI    string
	Args   []string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	return e.CLI + ": exit " + strconv.Itoa(e.Code) + ": " + e.Stderr
}
