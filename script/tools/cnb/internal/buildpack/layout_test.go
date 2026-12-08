package buildpack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// vendored 官方组件要并入布局，且保留 bin/detect -> run 的符号链接；
// 同名 <bp>/<version> 已由源码构建时以源码为准。
func TestLayoutMergesVendorWithSymlinks(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "paketo")
	writeFile(t, filepath.Join(src, "own", "buildpack.toml"), `
api = "0.12"
[buildpack]
  id = "paketo-buildpacks/own"
  version = "9.9.9"
  name = "own"
`, 0o644)
	writeFile(t, filepath.Join(src, "own", "bin", "build"), "#!/bin/sh\necho own\n", 0o755)

	vendor := filepath.Join(root, "vendor")
	vendBP := filepath.Join(vendor, "paketo-buildpacks_vend", "1.2.3")
	writeFile(t, filepath.Join(vendBP, "buildpack.toml"), `
api = "0.8"
[buildpack]
  id = "paketo-buildpacks/vend"
  version = "1.2.3"
  name = "vend"
`, 0o644)
	writeFile(t, filepath.Join(vendBP, "bin", "run"), "binary\n", 0o755)
	if err := os.Symlink("run", filepath.Join(vendBP, "bin", "detect")); err != nil {
		t.Fatal(err)
	}
	// 与源码同名的版本：源码优先，vendor 不应覆盖
	sameBP := filepath.Join(vendor, "paketo-buildpacks_own", "9.9.9")
	writeFile(t, filepath.Join(sameBP, "buildpack.toml"), `
api = "0.8"
[buildpack]
  id = "paketo-buildpacks/own"
  version = "9.9.9"
  name = "vendor-own"
`, 0o644)

	out := filepath.Join(root, "out")
	if err := Layout(src, out, vendor); err != nil {
		t.Fatalf("Layout: %v", err)
	}

	link := filepath.Join(out, "paketo-buildpacks_vend", "1.2.3", "bin", "detect")
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("vendor 组件未并入: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("vendor 的符号链接没有被保留")
	}
	if target, _ := os.Readlink(link); target != "run" {
		t.Errorf("符号链接目标 = %q, want run", target)
	}

	own, err := os.ReadFile(filepath.Join(out, "paketo-buildpacks_own", "9.9.9", "buildpack.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(own), `name = "own"`) {
		t.Errorf("源码组件被 vendor 覆盖了: %s", own)
	}
}

// 权限校验：common/*.sh 必须可读，bin/* 必须可执行且可读。
func TestValidateFileModes(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "paketo")
	writeFile(t, filepath.Join(src, "common", "ok.sh"), "ok\n", 0o644)
	writeFile(t, filepath.Join(src, "common", "hidden.sh"), "no\n", 0o600)
	writeFile(t, filepath.Join(src, "bp", "buildpack.toml"), `
api = "0.12"
[buildpack]
  id = "paketo-buildpacks/bp"
  version = "1.0.0"
  name = "bp"
`, 0o644)
	writeFile(t, filepath.Join(src, "bp", "bin", "build"), "#!/bin/sh\n", 0o644)

	errs := ValidateFileModes(src)
	var hasCommon, hasBin bool
	for _, e := range errs {
		if strings.Contains(e, "common/hidden.sh") {
			hasCommon = true
		}
		if strings.Contains(e, "bin/build") {
			hasBin = true
		}
	}
	if !hasCommon {
		t.Errorf("未检出 common 不可读：%v", errs)
	}
	if !hasBin {
		t.Errorf("未检出 bin 不可执行：%v", errs)
	}
}
