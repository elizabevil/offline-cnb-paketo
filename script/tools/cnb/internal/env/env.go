// Package env 集中定义 cnb 读取的环境变量名。
// 任何新环境变量必须先在这里登记，禁止在业务代码里写字符串字面量。
package env

const (
	// RepoRoot 覆盖仓库根目录。
	RepoRoot = "CNB_REPO_ROOT"
	// RootMarkers 覆盖仓库根标记文件，逗号分隔。
	RootMarkers = "CNB_ROOT_MARKERS"
	// LockFile 覆盖 lock 文件路径。
	LockFile = "LOCK_FILE"

	// SourceURL 是源码归档地址。
	SourceURL = "SOURCE_GET_URL"
	// Required 是限定参与的 buildpack。
	Required = "REQUIRED_BUILDPACKS"
	// OutputImage 是导出镜像名。
	OutputImage = "OUTPUT_IMAGE"
	// CacheImage 是缓存镜像名。
	CacheImage = "CACHE_IMAGE"

	// RunImage 是运行时基础镜像。
	RunImage = "CNB_RUN_IMAGE"
	// RunArchive 是运行时镜像归档路径。
	RunArchive = "CNB_RUN_IMAGE_ARCHIVE"
	// AppDir 是应用目录。
	AppDir = "CNB_APP_DIR"
	// LayersDir 是 layers 目录。
	LayersDir = "CNB_LAYERS_DIR"
	// PlatformDir 是 platform 目录。
	PlatformDir = "CNB_PLATFORM_DIR"
	// PlatformAPI 是 CNB platform API 版本。
	PlatformAPI = "CNB_PLATFORM_API"
	// ExportMode 是导出模式。
	ExportMode = "CNB_EXPORT_MODE"
	// LayoutDir 是 layout 输出目录。
	LayoutDir = "CNB_LAYOUT_DIR"
	// BuildpackAliases 是 buildpack 别名表。
	BuildpackAliases = "CNB_BUILDPACK_ALIASES"
	// LayerArchive 是层归档输出路径。
	LayerArchive = "CNB_LAYER_ARCHIVE"
	// RunUser 是 lifecycle 运行用户。
	RunUser = "CNB_RUN_USER"

	// OCITool 指定拉取 OCI 镜像的外部工具。
	OCITool = "CNB_OCI_TOOL"
	// ContainerCLI 指定容器运行时 CLI（podman/docker）。
	ContainerCLI = "CNB_CONTAINER_CLI"
	// MaterialsMirror 是物料下载镜像前缀。
	MaterialsMirror = "CNB_MATERIALS_MIRROR"
)
