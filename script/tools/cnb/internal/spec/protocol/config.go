package protocol

// Pipeline 配置的键名与错误定位用的字段路径前缀。
//
// 协议见 docs/design/base/protocol/PRT-004-pipeline-protocol.md。
const (
	FieldAPIVersion = "apiVersion"
	FieldKind       = "kind"
	FieldMetadata   = "metadata.name"

	FieldMaterials         = "materials"
	FieldMaterialsManifest = "materials.manifest"
	FieldMaterialsUse      = "materials.use"

	FieldImages               = "images"
	FieldImagesOutputRegistry = "images.output_registry"
	FieldTargets              = "images.targets"
	FieldUpstreams            = "images.upstreams"
	FieldVariants             = "images.variants"
	FieldOutputs              = "images.outputs"
	FieldInputs               = "images.inputs"

	FieldStages = "stages"
)

// Pipeline 配置里**字段名**（与结构体的 toml tag 一致）。
//
// 展开规则（哪些字段会被占位符展开）、错误信息里的字段路径都按名字列举，
// 这里给出唯一来源；spec/pipeline 与 plan 不再各写一份字面量。
const (
	// FieldCommand 是可执行文件字段（command）。
	FieldCommand = "command"
	// FieldArgs 是位置参数列表（args）。
	FieldArgs = "args"
	// FieldRun 是自由 argv（run）。
	FieldRun = "run"
	// FieldRequires 是运行前必须存在的文件列表（requires）。
	FieldRequires = "requires"
	// FieldEnv 是环境变量映射（env）。
	FieldEnv = "env"
	// FieldDockerfile 是 Dockerfile 路径（dockerfile）。
	FieldDockerfile = "dockerfile"
	// FieldContext 是构建上下文（context）。
	FieldContext = "context"
	// FieldContexts 是命名构建上下文（contexts）。
	FieldContexts = "contexts"
	// FieldBuildArgs 是构建参数（build_args）。
	FieldBuildArgs = "build_args"
	// FieldOutdir 是归档产出目录（outdir）。
	FieldOutdir = "outdir"
	// FieldArtifact 是归档文件名（artifact）。
	FieldArtifact = "artifact"
	// FieldOverrides 是条件覆盖列表（overrides）。
	FieldOverrides = "overrides"
)
