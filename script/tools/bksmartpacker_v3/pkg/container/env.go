package container

// EnvKey 是运行时配置环境变量的强类型 key。
// 所有读取和写入都使用这里的常量，避免散落字符串。
type EnvKey = string

// 环境变量 key 列表。
const (
	EnvRuntimeMode             EnvKey = "BKS_RUNTIME_MODE"
	EnvRuntimeDriver           EnvKey = "BKS_RUNTIME_DRIVER"
	EnvContainerCLI            EnvKey = "BKS_CONTAINER_CLI"
	EnvInnerContainerCLI       EnvKey = "BKS_INNER_CONTAINER_CLI"
	EnvBuilderUser             EnvKey = "BKS_BUILDER_USER"
	EnvBuilderUserNS           EnvKey = "BKS_BUILDER_USERNS"
	EnvDockerHostSock          EnvKey = "BKS_DOCKER_HOST_SOCK"
	EnvImageExportMode         EnvKey = "BKS_IMAGE_EXPORT_MODE"
	EnvNetwork                 EnvKey = "BKS_CONTAINER_NETWORK"
	EnvContainerMounts         EnvKey = "BKS_CONTAINER_MOUNTS"
	EnvRunImageArchiveHostFile EnvKey = "BKS_RUN_IMAGE_ARCHIVE_HOST_FILE"
	EnvCacheDir                EnvKey = "CNB_CACHE_DIR"
	EnvCacheHostDir            EnvKey = "BKS_CACHE_HOST_DIR"
	EnvWorkspaceHostDir        EnvKey = "BKS_WORKSPACE_HOST_DIR"
	EnvRuntimeImage            EnvKey = "BKS_RUNTIME_IMAGE"
	EnvSidecarTimeout          EnvKey = "BKS_SIDECAR_TIMEOUT"
	EnvBuildpackAliases        EnvKey = "BKS_BUILDPACK_ALIASES"
	EnvXDGRuntimeDir           EnvKey = "XDG_RUNTIME_DIR"

	// EnvRuntimeContainerRoot 是 sidecar 内 runtime volume 的挂载根。
	EnvRuntimeContainerRoot EnvKey = "BKS_RUNTIME_CONTAINER_ROOT"
	// EnvDockerHost 是 builder 容器内访问运行时 socket 的地址。
	EnvDockerHost EnvKey = "DOCKER_HOST"

	// lifecycle / builder 协议环境变量。
	EnvRequiredBuildpacks  EnvKey = "REQUIRED_BUILDPACKS"
	EnvOutputImage         EnvKey = "OUTPUT_IMAGE"
	EnvRunImage            EnvKey = "CNB_RUN_IMAGE"
	EnvSourceGetURL        EnvKey = "SOURCE_GET_URL"
	EnvUseDockerDaemon     EnvKey = "USE_DOCKER_DAEMON"
	EnvPlatformAPI         EnvKey = "CNB_PLATFORM_API"
	EnvTargetOS            EnvKey = "CNB_TARGET_OS"
	EnvTargetArch          EnvKey = "CNB_TARGET_ARCH"
	EnvCNBBuildpackAliases EnvKey = "CNB_BUILDPACK_ALIASES"
	EnvCacheImage          EnvKey = "CACHE_IMAGE"
	EnvRegistryAuth        EnvKey = "CNB_REGISTRY_AUTH"
	EnvCNBExportMode       EnvKey = "CNB_EXPORT_MODE"
	EnvLayerArchive        EnvKey = "CNB_LAYER_ARCHIVE"
	EnvRunImageArchive     EnvKey = "CNB_RUN_IMAGE_ARCHIVE"
)
