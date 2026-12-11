package pipeline

import (
	"maps"
	"slices"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// Expanded 是一个**会被占位符展开**的字段。
//
// 只列协议真正展开的字段：description / name / id 这类字面量字段不在其中
// （它们从不被展开，里面的 ${...} 只是文本）。展开规则由各 kind 自己声明
// （Stage.Expanded），不靠遍历结构体猜——猜会漏（嵌入的公共字段）也会多
// （不展开的字面量字段）。
type Expanded struct {
	// Path 是字段的配置路径（相对阶段或产出条目），如 "args[2]"、"env.FOO"。
	Path string
	// Value 是字段值（可能含占位符）。
	Value string
}

// expandedValue 返回一个会展开的字段。
func expandedValue(path, value string) Expanded {
	return Expanded{Path: path, Value: value}
}

// expandedList 返回列表里每个会展开的项。
func expandedList(field string, values []string) []Expanded {
	out := make([]Expanded, 0, len(values))
	for i, v := range values {
		out = append(out, expandedValue(protocol.ListPath(field, i), v))
	}
	return out
}

// expandedMap 返回映射里每个会展开的项（按 key 排序，路径稳定）。
func expandedMap(field string, values map[string]string) []Expanded {
	out := make([]Expanded, 0, len(values))
	for _, k := range slices.Sorted(maps.Keys(values)) {
		out = append(out, expandedValue(protocol.FieldPath(field, k), values[k]))
	}
	return out
}

// expanded 返回公共字段里会被展开的部分（目前只有 env）。
func (c StageCommon) expanded() []Expanded {
	return expandedMap(protocol.FieldEnv, c.Env)
}

// validateGlobalPlaceholders 校验全局阶段（per_target = false）不含 target 维度的
// 占位符。
//
// 全局阶段只跑一次，占位符只能按第一个 target 取值——写成 ${target.arch} 之类
// 会静默拿到某个 target 的值，等于把一个误配置固化成产物。
func validateGlobalPlaceholders(st Stage, path string) []error {
	c := st.Common()
	if c.PerTarget == nil || *c.PerTarget {
		return nil
	}
	var out []error
	for _, ref := range st.Expanded() {
		for _, name := range protocol.PlaceholderNames(ref.Value) {
			if !protocol.IsTargetScoped(name) {
				continue
			}
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(path, ref.Path),
				Value:  protocol.Placeholder(name),
				Reason: "global stage (per_target = false) must not use target-scoped placeholders",
			})
		}
	}
	return out
}
