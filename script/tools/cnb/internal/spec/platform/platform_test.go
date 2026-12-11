package platform

import (
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

func TestParseDefaults(t *testing.T) {
	env, err := Parse(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if env.AppDir != DefaultAppDir || env.LayersDir != DefaultLayersDir {
		t.Fatalf("默认值错误: %+v", env)
	}
	if env.ExportMode != ExportLayout {
		t.Fatalf("默认导出方式应为 layout: %v", env.ExportMode)
	}
}

func TestParseValues(t *testing.T) {
	m := map[string]string{
		EnvOutputImage: "app:1",
		EnvExportMode:  "daemon",
		EnvRunImage:    "run:1",
		EnvRequired:    "buildpack go 1.0;buildpack nodejs 2.0",
		EnvSourceURL:   "file:///tmp/source.tgz",
	}
	env, err := Parse(func(k string) string { return m[k] })
	if err != nil {
		t.Fatal(err)
	}
	if env.OutputImage != "app:1" || env.RunImage != "run:1" || env.ExportMode != ExportDaemon {
		t.Fatalf("字段解析错误: %+v", env)
	}
	// Required 保留原始值：格式由 protocol.ParseBuildpackRefs 解析。
	if env.Required != "buildpack go 1.0;buildpack nodejs 2.0" {
		t.Fatalf("required 解析错误: %v", env.Required)
	}
	refs := protocol.ParseBuildpackRefs(env.Required)
	if len(refs) != 2 || refs[0].Type != "buildpack" || refs[0].Name != "go" || refs[0].Version != "1.0" {
		t.Fatalf("buildpack 引用解析错误: %+v", refs)
	}
	if env.SourcePath() != "/tmp/source.tgz" {
		t.Fatalf("source path 错误: %q", env.SourcePath())
	}
}

func TestParseInvalidMode(t *testing.T) {
	m := map[string]string{EnvExportMode: "weird"}
	if _, err := Parse(func(k string) string { return m[k] }); err == nil {
		t.Fatal("非法导出方式应报错")
	}
}

func TestValidateLayoutNeedsDir(t *testing.T) {
	e := Env{ExportMode: ExportLayout}
	if err := e.Validate(); err == nil {
		t.Fatal("layout 缺目录应报错")
	}
}

func TestParseAliases(t *testing.T) {
	m := map[string]string{EnvBuildpackAliases: "bk-buildpack-go=paketo-buildpacks/go, x=y "}
	env, err := Parse(func(k string) string { return m[k] })
	if err != nil {
		t.Fatal(err)
	}
	if env.BuildpackAliases["bk-buildpack-go"] != "paketo-buildpacks/go" {
		t.Fatalf("别名解析错误: %v", env.BuildpackAliases)
	}
	if env.BuildpackAliases["x"] != "y" {
		t.Fatalf("空白未处理: %v", env.BuildpackAliases)
	}
	if empty, _ := Parse(func(string) string { return "" }); empty.BuildpackAliases != nil {
		t.Fatal("未设置时应为 nil")
	}
}
