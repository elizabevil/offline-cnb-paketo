package check

const (
	// ScopeLayout 校验目录结构。
	ScopeLayout = "layout"
	// ScopeImages 校验 images.toml。
	ScopeImages = "images"
	// ScopePipeline 校验 pipeline.toml。
	ScopePipeline = "pipeline"
	// ScopeBuildpack 校验 buildpack 与 order。
	ScopeBuildpack = "buildpack"
	// ScopeConfig 校验 build-vars.toml。
	ScopeConfig = "config"
	// ScopeMaterials 校验 assets.toml 声明。
	ScopeMaterials = "materials"

	pipelineFile  = "pipeline.toml"
	assetsFile    = "assets.toml"
	dockerDir     = "docker"
	variantsDir   = "variants"
	commonDir     = "common"
	orderFile     = "order.toml"
	debianDir     = "debian"
	builderFile   = "builder.dockerfile"
	projectDir    = "project"
	buildpacksDir = "buildpacks"
	paketoDir     = "paketo"
)
