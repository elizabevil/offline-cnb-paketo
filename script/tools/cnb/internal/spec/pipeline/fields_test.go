package pipeline

import (
	"reflect"
	"strings"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// protocol 里的字段名常量必须与结构体的 toml tag 一致：
// 展开规则与错误路径都按这些名字列举，改了 tag 而没改常量 → 静默失效。
func TestFieldNameConstantsMatchTags(t *testing.T) {
	cases := []struct {
		constant string
		value    string
		holder   any
		field    string
	}{
		{protocol.FieldCommand, protocol.FieldCommand, CNBStage{}, "Command"},
		{protocol.FieldArgs, protocol.FieldArgs, CNBStage{}, "Args"},
		{protocol.FieldRun, protocol.FieldRun, ShellStage{}, "Run"},
		{protocol.FieldRequires, protocol.FieldRequires, ShellStage{}, "Requires"},
		{protocol.FieldEnv, protocol.FieldEnv, StageCommon{}, "Env"},
		{protocol.FieldDockerfile, protocol.FieldDockerfile, Output{}, "Dockerfile"},
		{protocol.FieldContext, protocol.FieldContext, Output{}, "Context"},
		{protocol.FieldContexts, protocol.FieldContexts, Output{}, "Contexts"},
		{protocol.FieldBuildArgs, protocol.FieldBuildArgs, Output{}, "BuildArgs"},
		{protocol.FieldOutdir, protocol.FieldOutdir, Output{}, "Outdir"},
		{protocol.FieldArtifact, protocol.FieldArtifact, Output{}, "Artifact"},
		{protocol.FieldOverrides, protocol.FieldOverrides, Output{}, "Overrides"},
	}
	for _, c := range cases {
		f, ok := reflect.TypeOf(c.holder).FieldByName(c.field)
		if !ok {
			t.Errorf("%s: 字段 %s 不存在", c.constant, c.field)
			continue
		}
		tag := f.Tag.Get("toml")
		name, _, _ := strings.Cut(tag, ",")
		if name != c.value {
			t.Errorf("%s = %q，但 %s.%s 的 toml tag 是 %q", c.constant, c.value, reflect.TypeOf(c.holder), c.field, tag)
		}
	}
}
