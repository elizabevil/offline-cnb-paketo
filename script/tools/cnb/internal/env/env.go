// Package env 集中定义 cnb 读取的环境变量名。
// 任何新环境变量必须先在这里登记，禁止在业务代码里写字符串字面量。
package env

// Key 是环境变量名的类型别名。
type Key = string

const (
	// RepoRoot 覆盖仓库根目录。
	RepoRoot Key = "CNB_REPO_ROOT"
	// RootMarkers 覆盖仓库根标记文件，逗号分隔。
	RootMarkers Key = "CNB_ROOT_MARKERS"
	// LockFile 覆盖 lock 文件路径。
	LockFile Key = "LOCK_FILE"

	// SourceURL 是源码归档地址。
	SourceURL Key = "SOURCE_GET_URL"
	// Required 是限定参与的 buildpack。
	Required Key = "REQUIRED_BUILDPACKS"
	// OutputImage 是导出镜像名。
	OutputImage Key = "OUTPUT_IMAGE"
	// CacheImage 是缓存镜像名。
	CacheImage Key = "CACHE_IMAGE"
	// CacheDir 是层缓存目录（默认 <layers>/cache，由平台挂载）。
	CacheDir Key = "CNB_CACHE_DIR"

	// RunImage 是运行时基础镜像。
	RunImage Key = "CNB_RUN_IMAGE"
	// RunArchive 是运行时镜像归档路径。
	RunArchive Key = "CNB_RUN_IMAGE_ARCHIVE"
	// AppDir 是应用目录。
	AppDir Key = "CNB_APP_DIR"
	// LayersDir 是 layers 目录。
	LayersDir Key = "CNB_LAYERS_DIR"
	// PlatformDir 是 platform 目录。
	PlatformDir Key = "CNB_PLATFORM_DIR"
	// PlatformAPI 是 CNB platform API 版本。
	PlatformAPI Key = "CNB_PLATFORM_API"
	// ExportMode 是导出模式。
	ExportMode Key = "CNB_EXPORT_MODE"
	// LayoutDir 是 layout 输出目录。
	LayoutDir Key = "CNB_LAYOUT_DIR"
	// BuildpackAliases 是 buildpack 别名表。
	BuildpackAliases Key = "CNB_BUILDPACK_ALIASES"
	// LayerArchive 是层归档输出路径。
	LayerArchive Key = "CNB_LAYER_ARCHIVE"
	// RunUser 是 lifecycle 运行用户。
	RunUser Key = "CNB_RUN_USER"

	// OCITool 指定拉取 OCI 镜像的外部工具。
	OCITool Key = "CNB_OCI_TOOL"
	// ContainerCLI 指定容器运行时 CLI（podman/docker）。
	ContainerCLI Key = "CNB_CONTAINER_CLI"
	// MaterialsMirror 是物料下载镜像前缀。
	MaterialsMirror Key = "CNB_MATERIALS_MIRROR"
)
