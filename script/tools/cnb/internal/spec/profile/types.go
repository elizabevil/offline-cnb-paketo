// Package profile 定义流水线配置（K8s 结构 + 统一 exec stage）的解析与校验。
package profile

// APIVersion 与 Kind 的合法取值。
const (
	// APIVersionV1 是当前唯一支持的版本。
	APIVersionV1 = "cnb/v1"
	// KindPipeline 是流水线资源类型。
	KindPipeline = "Pipeline"
)

// ErrFieldVersion 等是校验错误里的字段名。
const (
	FieldAPIVersion = "apiVersion"
	FieldKind       = "kind"
	FieldMetadata   = "metadata.name"
	FieldProject    = "spec.project"
	FieldStages     = "spec.stages"
)

// File 是流水线配置的根结构。
type File struct {
	APIVersion string   `toml:"apiVersion"`
	Kind       string   `toml:"kind"`
	Metadata   Metadata `toml:"metadata"`
	Spec       Spec     `toml:"spec"`
}

// Metadata 是资源元信息。
type Metadata struct {
	Name string `toml:"name"`
}

// Spec 是流水线主体。
type Spec struct {
	Project Project          `toml:"project"`
	Assets  map[string]Asset `toml:"assets"`
	Stages  []Stage          `toml:"stages"`
	Checks  Checks           `toml:"checks,omitempty"`
}

// Checks declares static checks that are not expressible through stage argv.
type Checks struct {
	// Dockerfiles lists Dockerfiles whose COPY sources must exist.
	Dockerfiles []DockerfileCheck `toml:"dockerfiles,omitempty"`
}

// DockerfileCheck pins one Dockerfile, the contexts its COPY uses, and the
// build args needed to expand variables inside COPY sources.
type DockerfileCheck struct {
	Path     string            `toml:"path"`
	Context  string            `toml:"context,omitempty"`  // default: project dir
	Contexts map[string]string `toml:"contexts,omitempty"` // named --from contexts
	Args     map[string]string `toml:"args,omitempty"`     // COPY 变量取值（同 --build-arg）
}

// Project 是项目标识与默认平台。
type Project struct {
	// Assets is the material manifest path, relative to this config file.
	// It links the project to a materials root (default "assets.toml").
	Assets   string `toml:"assets,omitempty"`
	Platform string `toml:"platform"`
	// Libc 是目标 C 运行库：gnu | musl（默认 gnu）。
	Libc string `toml:"libc,omitempty"`
	// Base 是各平台的运行时基础镜像（如 debian 的 arch 专用 tag）。
	Base map[string]string `toml:"base,omitempty"`
	// Registry 是推送镜像的仓库前缀（默认 localhost）。
	Registry string `toml:"registry,omitempty"`
	// Prep 是各平台定制基础镜像的 prep 阶段镜像。
	Prep map[string]string `toml:"prep,omitempty"`
	// BaseDistroless 是定制 distroless base 的上游镜像。
	BaseDistroless string `toml:"base_distroless,omitempty"`
	// RuntimeBase 是 runtime sidecar 各平台的基础镜像。
	RuntimeBase map[string]string `toml:"runtime_base,omitempty"`
}

// Asset 是本项目锁定的物料版本。
type Asset struct {
	Version   string   `toml:"version,omitempty"`
	Platforms []string `toml:"platforms,omitempty"`
}

// Stage is one execution step: exactly one command, no type dispatch.
type Stage struct {
	Name string `toml:"name"`
	// Description documents the stage; it never affects execution.
	Description     string            `toml:"description,omitempty"`
	Run             []string          `toml:"run"`
	Workdir         string            `toml:"workdir"`
	Env             map[string]string `toml:"env,omitempty"`
	Timeout         string            `toml:"timeout,omitempty"`
	ContinueOnError bool              `toml:"continueOnError,omitempty"`
}
