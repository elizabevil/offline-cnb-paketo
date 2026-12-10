package protocol

// Pipeline 配置的键名与错误定位用的字段路径前缀。
//
// 协议见 docs/design/base/protocol/PRT-004-pipeline-protocol.md。
const (
	FieldAPIVersion = "apiVersion"
	FieldKind       = "kind"
	FieldMetadata   = "metadata.name"

	FieldTargets = "targets"

	FieldMaterials         = "materials"
	FieldMaterialsManifest = "materials.manifest"
	FieldMaterialsUse      = "materials.use"

	FieldImages         = "images"
	FieldImagesRegistry = "images.registry"
	FieldUpstreams      = "images.upstreams"
	FieldVariants       = "images.variants"
	FieldContracts      = "images.contracts"

	FieldStages = "stages"
)
