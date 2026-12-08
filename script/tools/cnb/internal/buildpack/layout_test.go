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

// 共享脚本只注入到「bin/build 里引用了 _<name>」的组件，
// 并且是普通文件（0644），不是符号链接。
func TestLayoutInjectsSharedScripts(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "paketo")
	writeFile(t, filepath.Join(src, "common", "uv.sh"), "shared-uv\n", 0o644)
	writeFile(t, filepath.Join(src, "uses", "buildpack.toml"),
		"api = \"0.12\"\n[buildpack]\n  id = \"paketo-buildpacks/uses\"\n  version = \"1.0.0\"\n  name = \"uses\"\n", 0o644)
	writeFile(t, filepath.Join(src, "uses", "bin", "build"), "#!/bin/sh\n. _uv.sh\n", 0o755)
	writeFile(t, filepath.Join(src, "plain", "buildpack.toml"),
		"api = \"0.12\"\n[buildpack]\n  id = \"paketo-buildpacks/plain\"\n  version = \"1.0.0\"\n  name = \"plain\"\n", 0o644)
	writeFile(t, filepath.Join(src, "plain", "bin", "build"), "#!/bin/sh\necho plain\n", 0o755)

	out := filepath.Join(root, "out")
	if err := Layout(src, out, ""); err != nil {
		t.Fatalf("Layout: %v", err)
	}

	injected := filepath.Join(out, "paketo-buildpacks_uses", "1.0.0", "bin", "_uv.sh")
	info, err := os.Lstat(injected)
	if err != nil {
		t.Fatalf("引用共享脚本的组件没有注入: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Errorf("注入的共享脚本不应是符号链接")
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Errorf("注入文件权限 = %o, want 644", perm)
	}
	if _, err := os.Stat(filepath.Join(out, "paketo-buildpacks_plain", "1.0.0", "bin", "_uv.sh")); !os.IsNotExist(err) {
		t.Errorf("未引用共享脚本的组件不应被注入")
	}
}

// vendored 官方组件要并入布局，且保留 bin/detect -> run 的符号链接；
// 同名 <bp>/<version> 已由源码构建时以源码为准。
func TestLayoutMergesVendorWithSymlinks(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "paketo")
	writeFile(t, filepath.Join(src, "own", "buildpack.toml"),
		"api = \"0.12\"\n[buildpack]\n  id = \"paketo-buildpacks/own\"\n  version = \"9.9.9\"\n  name = \"own\"\n", 0o644)
	writeFile(t, filepath.Join(src, "own", "bin", "build"), "#!/bin/sh\necho own\n", 0o755)

	vendor := filepath.Join(root, "vendor")
	vendBP := filepath.Join(vendor, "paketo-buildpacks_vend", "1.2.3")
	writeFile(t, filepath.Join(vendBP, "buildpack.toml"),
		"api = \"0.8\"\n[buildpack]\n  id = \"paketo-buildpacks/vend\"\n  version = \"1.2.3\"\n  name = \"vend\"\n", 0o644)
	writeFile(t, filepath.Join(vendBP, "bin", "run"), "binary\n", 0o755)
	if err := os.Symlink("run", filepath.Join(vendBP, "bin", "detect")); err != nil {
		t.Fatal(err)
	}
	// 与源码同名的版本：源码优先，vendor 不应覆盖
	sameBP := filepath.Join(vendor, "paketo-buildpacks_own", "9.9.9")
	writeFile(t, filepath.Join(sameBP, "buildpack.toml"),
		"api = \"0.8\"\n[buildpack]\n  id = \"paketo-buildpacks/own\"\n  version = \"9.9.9\"\n  name = \"vendor-own\"\n", 0o644)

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
	if want := "name = \"own\"\n"; !strings.Contains(string(own), want) {
		t.Errorf("源码组件被 vendor 覆盖了: %s", own)
	}
}
