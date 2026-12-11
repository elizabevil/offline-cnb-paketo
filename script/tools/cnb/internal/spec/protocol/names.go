package protocol

import (
	"strconv"
	"strings"
)

// 本文件是协议字符串的唯一构造函数：占位符、阶段字段路径、阶段名、镜像/归档
// 占位符都在这里拼。其它包只调用这些函数，不自己写 "stages[" + name + "]" 之类
// 的拼接——格式一旦变化（比如加引号、改分隔符）只需要改这里。

// PlaceholderPrefix / PlaceholderSuffix 界定占位符边界。
const (
	PlaceholderPrefix = "${"
	PlaceholderSuffix = "}"
)

// Placeholder 渲染占位符：${name}。
func Placeholder(name string) string { return PlaceholderPrefix + name + PlaceholderSuffix }

// PlaceholderNames 返回字符串里的全部占位符名（不含 ${}）。
//
// 占位符语法是协议的一部分，解析只此一处：其它包要取引用就调它，不要各自
// 再写一遍扫描逻辑。
//
// `$${...}` 是转义写法（输出字面量 ${...}），不算引用，这里跳过。
func PlaceholderNames(s string) []string {
	var out []string
	for i := 0; i+1 < len(s); i++ {
		if s[i] != '$' {
			continue
		}
		if s[i+1] == '$' {
			i++
			continue
		}
		if s[i+1] != '{' {
			continue
		}
		name, _, ok := strings.Cut(s[i+2:], "}")
		if !ok {
			return out
		}
		out = append(out, name)
		i += 2 + len(name)
	}
	return out
}

// OutputName 是镜像引用占位符名：output.<id>。
func OutputName(imageID string) string { return "output." + imageID }

// OutputRef 渲染镜像引用占位符：${output.<id>}。
func OutputRef(imageID string) string { return Placeholder(OutputName(imageID)) }

// ArtifactName 是归档占位符名：artifact.<id>。
func ArtifactName(imageID string) string { return "artifact." + imageID }

// ArtifactRef 渲染归档占位符：${artifact.<id>}。
func ArtifactRef(imageID string) string { return Placeholder(ArtifactName(imageID)) }

// AssetName 是物料占位符名：asset.<id>.<field>。
func AssetName(assetID, field string) string { return "asset." + assetID + "." + field }

// AssetRef 渲染物料占位符：${asset.<id>.<field>}。
func AssetRef(assetID, field string) string { return Placeholder(AssetName(assetID, field)) }

// StageField 渲染阶段字段的配置路径：stages[<name>].<field>。
func StageField(stage, field string) string { return "stages[" + stage + "]." + field }

// StageListField 渲染阶段列表字段的单项路径：stages[<name>].<field>[<index>]。
func StageListField(stage, field string, index int) string {
	return StageField(stage, field) + "[" + strconv.Itoa(index) + "]"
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

// ImageField 渲染镜像契约字段的配置路径：images[<id>].<field>。
func ImageField(imageID, field string) string { return "images[" + imageID + "]." + field }

// StageName 渲染展开后的阶段名：全局阶段是 <name>，按 target 展开是 <name>@<target>。
func StageName(name, target string) string {
	if target == "" {
		return name
	}
	return name + "@" + target
}

// ElementPath 渲染数组元素的配置路径：<table>[<index>]。
func ElementPath(table string, index int) string { return table + "[" + strconv.Itoa(index) + "]" }

// TablePath 渲染具名表的配置路径：<table>.<name>。
func TablePath(table, name string) string { return table + "." + name }

// FieldPath 在元素路径后追加字段：<base>.<field>。
func FieldPath(base, field string) string { return base + "." + field }
