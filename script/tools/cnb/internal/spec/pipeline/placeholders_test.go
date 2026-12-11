package pipeline

import (
	"strings"
	"testing"
)

// 全局阶段（per_target = false）里用了 target 维度占位符 → 必须报错。
//
// 这条以前漏检：反射遍历按 toml tag 走，嵌入的 StageCommon 自身没有 tag，
// 整个被跳过 → env / needs / workdir 从不检查。
func TestGlobalStageEnvTargetScopedIsRejected(t *testing.T) {
	f := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "cnb"
args = ["generate"]
env = { ARCH = "${target.arch}" }
`)
	errsOut := f.Validate()
	if len(errsOut) == 0 {
		t.Fatal("全局阶段的 env 用 ${target.arch} 应报错")
	}
	if got := errsOut[0].Error(); !strings.Contains(got, "env.ARCH") {
		t.Errorf("错误信息应指出字段: %v", got)
	}
}

// description / name / id 是字面量字段，从不被展开：里面的 ${...} 只是文本。
func TestLiteralFieldsAreNotTreatedAsReferences(t *testing.T) {
	f := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
description = "mentions ${target.arch} as text"
command = "cnb"
args = ["generate"]
`)
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("description 不该被当作占位符引用: %v", errsOut)
	}
}

// Expanded 只列真正会展开的字段。
func TestExpandedListsOnlyExpandedFields(t *testing.T) {
	common := StageCommon{Name: "load", Env: map[string]string{"A": "${runtime.repo}"}}
	st := ScriptStage{
		StageCommon: common,
		Command:     "docker/runtime/load.sh",
		Args:        []string{"pind", "${artifact.x}"},
	}
	refs := st.Expanded()
	paths := map[string]string{}
	for _, r := range refs {
		paths[r.Path] = r.Value
	}
	if _, ok := paths["name"]; ok {
		t.Error("name 不是展开字段")
	}
	if _, ok := paths["command"]; !ok {
		t.Error("command 应是展开字段")
	}
	if _, ok := paths["args[1]"]; !ok {
		t.Error("args[1] 应是展开字段")
	}
	if _, ok := paths["env.A"]; !ok {
		t.Error("env.A 应是展开字段")
	}
}
