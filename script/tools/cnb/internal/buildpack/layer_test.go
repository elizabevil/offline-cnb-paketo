package buildpack

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteLayerTypesAndEnv(t *testing.T) {
	root := t.TempDir()
	layer := filepath.Join(root, "paketo-buildpacks_pip-install", "site-packages")

	spec := LayerSpec{
		Dir:   layer,
		Types: LayerTypes{Launch: true, Build: true, Cache: false},
		Env: []EnvEntry{
			{Name: "PATH", Value: "/venv/bin:/py/bin", Mode: EnvModePrepend},
			{Name: "PATH", Value: ":", Mode: EnvModeDelim},
			{Name: "PYTHONPYCACHEPREFIX", Value: "/tmp", Mode: EnvModeDefault},
			{Name: "FOO", Value: "bar"},
		},
	}
	if err := spec.Write(); err != nil {
		t.Fatalf("WriteLayer: %v", err)
	}

	raw, err := os.ReadFile(layer + ".toml")
	if err != nil {
		t.Fatalf("layer.toml 未生成: %v", err)
	}
	want := "[types]\nlaunch = true\nbuild = true\ncache = false\n"
	if string(raw) != want {
		t.Errorf("layer.toml = %q, want %q", raw, want)
	}

	for name, want := range map[string]string{
		"PATH.prepend":                "/venv/bin:/py/bin",
		"PATH.delim":                  ":",
		"PYTHONPYCACHEPREFIX.default": "/tmp",
		"FOO":                         "bar",
	} {
		got, err := os.ReadFile(filepath.Join(layer, "env", name))
		if err != nil {
			t.Fatalf("env/%s 未生成: %v", name, err)
		}
		if string(got) != want {
			t.Errorf("env/%s = %q, want %q", name, got, want)
		}
	}
}

func TestWriteLayerRejectsBadInput(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name string
		spec LayerSpec
	}{
		{"无类型", LayerSpec{Dir: filepath.Join(root, "a")}},
		{"非法目录", LayerSpec{Dir: "/", Types: LayerTypes{Build: true}}},
		{"非法变量名", LayerSpec{Dir: filepath.Join(root, "b"), Types: LayerTypes{Build: true},
			Env: []EnvEntry{{Name: "1BAD", Value: "x"}}}},
		{"非法 mode", LayerSpec{Dir: filepath.Join(root, "c"), Types: LayerTypes{Build: true},
			Env: []EnvEntry{{Name: "OK", Value: "x", Mode: "bogus"}}}},
	}
	for _, c := range cases {
		if err := c.spec.Write(); err == nil {
			t.Errorf("%s: 期望报错，实际通过", c.name)
		}
	}
}

func TestParseLayerTypesAndEnvEntry(t *testing.T) {
	types, err := ParseLayerTypes("launch, build ,cache")
	if err != nil {
		t.Fatalf("ParseLayerTypes: %v", err)
	}
	if !types.Launch || !types.Build || !types.Cache {
		t.Errorf("解析结果 = %+v", types)
	}
	if _, err := ParseLayerTypes("nope"); err == nil {
		t.Error("未知类型应当报错")
	}
	if _, err := ParseLayerTypes(""); err == nil {
		t.Error("空类型应当报错")
	}

	e, err := ParseEnvEntry("PATH=/a:b=c", EnvModePrepend)
	if err != nil {
		t.Fatalf("ParseEnvEntry: %v", err)
	}
	if e.Name != "PATH" || e.Value != "/a:b=c" || e.Mode != EnvModePrepend {
		t.Errorf("解析结果 = %+v", e)
	}
	if _, err := ParseEnvEntry("NOVALUE", EnvModeSet); err == nil {
		t.Error("缺少 '=' 应当报错")
	}
}
