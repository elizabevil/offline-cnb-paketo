package protocol

// Pipeline 配置的键名与错误定位用的字段路径前缀。
//
// 协议见 docs/design/base/protocol/PRT-004-pipeline-protocol.md。
const (
	FieldAPIVersion = "apiVersion"
	FieldKind       = "kind"
	FieldMetadata   = "metadata.name"
	FieldProject    = "project"
	FieldTargets    = "project.targets"
	FieldVariants   = "project.variants"
	FieldBase       = "base"
	FieldAssets     = "project.assets"
	FieldImages     = "images"
	FieldStages     = "stages"
)
