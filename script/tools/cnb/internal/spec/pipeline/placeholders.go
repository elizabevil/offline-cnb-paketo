package pipeline

import (
	"fmt"
	"reflect"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// targetScopedPrefixes 是只有在具体 target 下才有确定值的占位符命名空间。
var targetScopedPrefixes = []string{"target.", "upstreams.", "variant.", "output.", "artifact."}

// isTargetScoped 判断占位符是否依赖具体 target。
//
// 物料占位符里只有 path / image 按平台取值，version 是全局的。
func isTargetScoped(name string) bool {
	for _, prefix := range targetScopedPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	if strings.HasPrefix(name, "asset.") {
		return strings.HasSuffix(name, ".path") || strings.HasSuffix(name, ".image")
	}
	return false
}

// placeholderRef 是阶段里的一个占位符引用。
type placeholderRef struct {
	// Path 是阶段内的字段路径，如 args[2]、env.FOO、variants.distroless.build_args.X。
	Path string
	// Name 是占位符名（不含 ${}）。
	Name string
}

// stagePlaceholders 返回阶段里所有占位符引用。
//
// 用反射遍历而不是逐字段列举：新增字段不需要再补一份「哪些字符串会被展开」
// 的清单，也不会漏掉某个字段。
func stagePlaceholders(st Stage) []placeholderRef {
	var out []placeholderRef
	collectPlaceholders(reflect.ValueOf(st), "", &out)
	return out
}

// outputPlaceholders 返回产出镜像里所有占位符引用。
func outputPlaceholders(o Output) []placeholderRef {
	var out []placeholderRef
	collectPlaceholders(reflect.ValueOf(o), "", &out)
	return out
}

// collectPlaceholders 递归收集 v 里的字符串占位符。
func collectPlaceholders(v reflect.Value, path string, out *[]placeholderRef) {
	switch v.Kind() {
	case reflect.String:
		for _, name := range placeholderNames(v.String()) {
			*out = append(*out, placeholderRef{Path: path, Name: name})
		}
	case reflect.Slice:
		for i := range v.Len() {
			collectPlaceholders(v.Index(i), fmt.Sprintf("%s[%d]", path, i), out)
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			collectPlaceholders(v.MapIndex(key), joinPath(path, key.String()), out)
		}
	case reflect.Struct:
		t := v.Type()
		for i := range t.NumField() {
			field := t.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
			if name == "" || name == "-" || !field.IsExported() {
				continue
			}
			collectPlaceholders(v.Field(i), joinPath(path, name), out)
		}
	}
}

// joinPath 拼接字段路径。
func joinPath(base, name string) string {
	if base == "" {
		return name
	}
	return base + "." + name
}

// PlaceholderNames 返回字符串里的全部占位符名（不含 ${}）。
//
// 供其它包解析阶段参数里的占位符引用（如 ${artifact.<id>}）。
func PlaceholderNames(s string) []string { return placeholderNames(s) }

// placeholderNames 返回字符串里的全部占位符名（不含 ${}）。
//
// `$${...}` 是转义写法（输出字面量），不算引用，这里必须跳过——否则全局阶段
// 会因为一段字面 shell 变量被误判成 target 维度引用。
func placeholderNames(s string) []string {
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
	for _, ref := range stagePlaceholders(st) {
		if !isTargetScoped(ref.Name) {
			continue
		}
		out = append(out, &errs.Invalid{
			Field:  joinPath(path, ref.Path),
			Value:  protocol.Placeholder(ref.Name),
			Reason: "global stage (per_target = false) must not use target-scoped placeholders",
		})
	}
	return out
}
