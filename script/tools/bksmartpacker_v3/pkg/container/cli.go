package container

import (
	"context"
	"io"
)

// Client 包装具体的 podman/docker 实现。
type Client struct{ runtimeBackend }

// runtimeBackend 是内部实现接口，不作为导出契约。
type runtimeBackend interface {
	Name() string
	Run(ctx context.Context, opts RunOptions) error
	Remove(ctx context.Context, name string) error
	Save(ctx context.Context, opts SaveOptions) error
	LoadAs(ctx context.Context, archive, reference string) error
	ImageExists(ctx context.Context, reference string) (bool, error)
	ImagePlatform(ctx context.Context, reference string) (Platform, error)
	ImageLabel(ctx context.Context, reference, key string) (string, error)
	Import(ctx context.Context, opts ImportOptions) error
	Tag(ctx context.Context, source, target string) error
	Images(ctx context.Context) ([]string, error)
	Output(ctx context.Context, args ...string) (string, error)
	VolumeExists(ctx context.Context, name string) (bool, error)
	VolumeCreate(ctx context.Context, name string) error
	Logs(ctx context.Context, name string) error
}

// Mount 是容器挂载。
type Mount struct {
	Type     string
	Source   string
	Target   string
	ReadOnly bool
}

// RunOptions 描述一次容器启动。
type RunOptions struct {
	Image      string
	Name       string
	Platform   string
	User       string
	Userns     string
	Network    string
	Privileged bool
	Detach     bool
	AutoRemove bool
	Mounts     []Mount
	Env        []string
	Command    []string
	ExtraArgs  []string
	Stdin      io.Reader
}

// SaveOptions 描述一次镜像导出。
type SaveOptions struct {
	Images  []string
	Archive string
	Format  string
}

// ImportOptions 描述一次镜像导入。
type ImportOptions struct {
	Platform string
	Image    string
	Stdin    io.Reader
	// Labels 是导入时写进镜像配置的 OCI label（如 io.buildpacks.base.distro.*）。
	Labels map[string]string
}

// NewClient 按后端与二进制创建 CLI。
func NewClient(backend Backend, binary, socket string) *Client {
	base := newBase(backend, binary, socket)
	if backend == BackendDocker {
		return &Client{runtimeBackend: &docker{base}}
	}
	return &Client{runtimeBackend: &podman{base}}
}
