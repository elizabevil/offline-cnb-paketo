package env

// Key 是环境变量名的类型别名。
type Key = string

// 运行时模式与驱动。
const (
	// RuntimeMode 是运行时模式：host-podman / host-docker / pind / dind。
	RuntimeMode Key = "BKS_RUNTIME_MODE"
	// RuntimeDriver 是运行时驱动：host / managed。
	RuntimeDriver Key = "BKS_RUNTIME_DRIVER"
	// RuntimeImage 是 managed runtime sidecar 镜像。
	RuntimeImage Key = "BKS_RUNTIME_IMAGE"
	// SidecarTimeout 是 sidecar 启动超时。
	SidecarTimeout Key = "BKS_SIDECAR_TIMEOUT"
	// RuntimeContainerRoot 是 sidecar 内 runtime volume 根。
	RuntimeContainerRoot Key = "BKS_RUNTIME_CONTAINER_ROOT"
)

// 容器 CLI 与 socket。
const (
	// ContainerCLI 是 outer runtime CLI。
	ContainerCLI Key = "BKS_CONTAINER_CLI"
	// InnerContainerCLI 是 inner runtime CLI。
	InnerContainerCLI Key = "BKS_INNER_CONTAINER_CLI"
	// DockerHostSock 是宿主 Docker/Podman socket。
	DockerHostSock Key = "BKS_DOCKER_HOST_SOCK"
	// DockerHost 是 builder 内 Docker 客户端标准变量。
	DockerHost Key = "DOCKER_HOST"
	// XDGRuntimeDir 是 XDG 运行时目录。
	XDGRuntimeDir Key = "XDG_RUNTIME_DIR"
)

// 构建容器与用户。
const (
	// BuilderUser 是 builder 用户。
	BuilderUser Key = "BKS_BUILDER_USER"
	// BuilderUserNS 是 builder userns。
	BuilderUserNS Key = "BKS_BUILDER_USERNS"
	// ContainerNetwork 是构建容器 / sidecar 网络。
	ContainerNetwork Key = "BKS_CONTAINER_NETWORK"
	// ContainerMounts 是额外容器挂载。
	ContainerMounts Key = "BKS_CONTAINER_MOUNTS"
)

// 缓存、工作区与导出。
const (
	// CacheHostDir 是宿主缓存根目录。
	CacheHostDir Key = "BKS_CACHE_HOST_DIR"
	// CacheContainerDir 是 builder 内缓存目录。
	CacheContainerDir Key = "CNB_CACHE_DIR"
	// WorkspaceHostDir 是宿主构建工作区。
	WorkspaceHostDir Key = "BKS_WORKSPACE_HOST_DIR"
	// RuntimeHostDir 是宿主 SDK 根目录。
	RuntimeHostDir Key = "BKS_RUNTIME_HOST_DIR"
	// WheelsDir 是本地 Python wheel 目录。
	WheelsDir Key = "BKS_WHEELS_DIR"
	// PyWheelsRoot 是 builder 内 Python wheel 根目录。
	PyWheelsRoot Key = "BKS_PY_WHEELS_ROOT"
	// RunImageArchiveHostFile 是宿主 run image 归档文件。
	RunImageArchiveHostFile Key = "BKS_RUN_IMAGE_ARCHIVE_HOST_FILE"
	// ImageExportMode 是应用镜像导出方式。
	ImageExportMode Key = "BKS_IMAGE_EXPORT_MODE"
	// BuildpackAliases 是 buildpack 别名输入。
	BuildpackAliases Key = "BKS_BUILDPACK_ALIASES"
)

// CNB / lifecycle 协议。
const (
	// RequiredBuildpacks 限定参与的 buildpack。
	RequiredBuildpacks Key = "REQUIRED_BUILDPACKS"
	// OutputImage 是导出镜像名。
	OutputImage Key = "OUTPUT_IMAGE"
	// RunImage 是运行时基础镜像。
	RunImage Key = "CNB_RUN_IMAGE"
	// SourceGetURL 是源码归档地址。
	SourceGetURL Key = "SOURCE_GET_URL"
	// UseDockerDaemon 启用 Docker daemon。
	UseDockerDaemon Key = "USE_DOCKER_DAEMON"
	// PlatformAPI 是 CNB platform API 版本。
	PlatformAPI Key = "CNB_PLATFORM_API"
	// TargetOS 是目标操作系统。
	TargetOS Key = "CNB_TARGET_OS"
	// TargetArch 是目标架构。
	TargetArch Key = "CNB_TARGET_ARCH"
	// CacheTarget 是缓存 target linux-<arch>-<libc>，由平台从 builder 镜像推导后下发。
	CacheTarget Key = "CNBX_CACHE_TARGET"
	// BuilderLibc 是 builder 镜像声明的 libc。
	BuilderLibc Key = "BP_BUILDER_LIBC"
	// CNBBuildpackAliases 是 CNB buildpack 别名。
	CNBBuildpackAliases Key = "CNBX_BUILDPACK_ALIASES"
	// CacheImage 是缓存镜像名。
	CacheImage Key = "CACHE_IMAGE"
	// RegistryAuth 是镜像仓库凭证。
	RegistryAuth Key = "CNB_REGISTRY_AUTH"
	// CNBExportMode 是 cnb 导出方式。
	CNBExportMode Key = "CNBX_EXPORT_MODE"
	// LayerArchive 是层归档输出路径。
	LayerArchive Key = "CNBX_LAYER_ARCHIVE"
	// RunImageArchive 是运行时镜像归档路径。
	RunImageArchive Key = "CNBX_RUN_IMAGE_ARCHIVE"
)

// 日志。
const (
	// LogLevel 控制 bksmartpacker 日志级别。
	LogLevel Key = "BKS_LOG_LEVEL"
	// NoColor 禁用彩色日志。
	NoColor Key = "NO_COLOR"
)
