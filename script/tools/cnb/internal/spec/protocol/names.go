package protocol

import (
	"slices"
	"strconv"
)

// 本文件是协议字符串的唯一构造函数：占位符、阶段字段路径、阶段名、镜像/归档
// 占位符都在这里拼。其它包只调用这些函数，不自己写 "stages[" + name + "]" 之类
// 的拼接——格式一旦变化（比如加引号、改分隔符）只需要改这里。

// PlaceholderPrefix / PlaceholderSuffix 界定占位符边界。
const (
	PlaceholderPrefix = "${"
	PlaceholderSuffix = "}"
)

// Identified 是有稳定 id 的条目。
//
// 错误信息里要列"已知值"时，用它泛型收集各条目的 id。
type Identified interface {
	// Ident 返回该条目的 id。
	Ident() string
}

// IDs 收集一组条目的 id 并排序（错误信息里列已知值用）。
func IDs[T Identified](items []T) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Ident())
	}
	slices.Sort(out)
	return out
}

// Placeholder 渲染占位符：${name}。
func Placeholder(name string) string { return PlaceholderPrefix + name + PlaceholderSuffix }

// OutputName 是镜像引用占位符名：output.<id>。
func OutputName(imageID string) string { return "output." + imageID }

// OutputRef 渲染镜像引用占位符：${output.<id>}。
func OutputRef(imageID string) string { return Placeholder(OutputName(imageID)) }

// ArtifactName 是归档占位符名：artifact.<id>。
func ArtifactName(imageID string) string { return "artifact." + imageID }

// AssetName 是物料占位符名：asset.<id>.<field>。
func AssetName(assetID, field string) string { return "asset." + assetID + "." + field }

// StageField 渲染阶段字段的配置路径：stages[<name>].<field>。
func StageField(stage, field string) string { return "stages[" + stage + "]." + field }

// StageListField 渲染阶段列表字段的单项路径：stages[<name>].<field>[<index>]。
func StageListField(stage, field string, index int) string {
	return ListFieldPath(FieldStages+"["+stage+"]", field, index)
}

// ListFieldPath 渲染列表字段单项的路径：<base>.<field>[<index>]。
func ListFieldPath(base, field string, index int) string {
	return FieldPath(base, field) + ListPath("", index)
}

// ListPath 渲染列表字段单项的相对路径：<field>[<index>]。
func ListPath(field string, index int) string {
	return field + "[" + strconv.Itoa(index) + "]"
}

// StageKindField 渲染按 kind 分表的阶段字段路径：stages.<kind>[<index>].<field>。
// field 为空时只返回元素路径（stages.<kind>[<index>]）。
func StageKindField(kind string, index int, field string) string {
	base := FieldStages + "." + kind + "[" + strconv.Itoa(index) + "]"
	if field == "" {
		return base
	}
	return base + "." + field
}

// StageName 渲染展开后的阶段名：全局阶段是 <name>，按 target 展开是 <name>@<target>。
func StageName(name, target string) string {
	if target == "" {
		return name
	}
	return name + "@" + target
}

// ElementPath 渲染数组元素的配置路径：<table>[<index>]。
func ElementPath(table string, index int) string { return table + "[" + strconv.Itoa(index) + "]" }

// FieldPath 在元素路径后追加字段：<base>.<field>。
func FieldPath(base, field string) string { return base + "." + field }
