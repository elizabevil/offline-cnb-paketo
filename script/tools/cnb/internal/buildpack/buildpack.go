// Package buildpack 读取 buildpack.toml 并生成 builder 所需的布局与参数。
package buildpack

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	specbuildpack "learn-cnb-paketo/tools/cnb/internal/spec/buildpack"
)

// Meta 是 buildpack.toml 中的身份信息。
type Meta struct {
	Dir     string
	ID      string
	Version string
}

// Scan 读取 dir 下每个子目录的 buildpack.toml。
func Scan(dir string) ([]Meta, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Meta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name(), buildpackFile)
		m, err := specbuildpack.Read(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		out = append(out, Meta{Dir: e.Name(), ID: m.ID, Version: m.Version})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

// Layout 生成 CNB 所需的 <id>/<version>/ 目录。
//
// 除按 buildpack.toml 复制外，还做两件 CLI 与 justfile 必须一致的事：
//   - 共享脚本注入：<src>/common/*.sh 被引用（bin/build 里出现 _<name>）时复制进 bin/
//   - vendor 合并：<src>/../vendor/<bp>/<version>/ 一并放进布局（官方二进制组件）
//
// vendorDir 为空时自动探测 <src>/../vendor，不存在则跳过。
func Layout(src, dst, vendorDir string) error {
	if dst == "" || dst == string(filepath.Separator) {
		return fmt.Errorf("refusing to clean output directory %q", dst)
	}
	metas, err := Scan(src)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	for _, m := range metas {
		target := filepath.Join(dst, strings.ReplaceAll(m.ID, "/", "_"), m.Version)
		if err := os.MkdirAll(target, dirMode); err != nil {
			return err
		}
		if err := copyDir(filepath.Join(src, m.Dir), target); err != nil {
			return err
		}
		if err := injectSharedScripts(src, target); err != nil {
			return err
		}
	}
	if vendorDir == "" {
		vendorDir = filepath.Join(filepath.Dir(src), vendorDirName)
	}
	if err := mergeVendor(vendorDir, dst); err != nil {
		return err
	}
	return nil
}

// injectSharedScripts 把 <src>/common/*.sh 注入到引用它的 buildpack 的 bin/ 下。
// 引用形式固定为 "_<文件名>"，例如 common/uv.sh → bin/_uv.sh。
func injectSharedScripts(src, target string) error {
	commonDir := filepath.Join(src, sharedDirName)
	entries, err := os.ReadDir(commonDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	build, err := os.ReadFile(filepath.Join(target, BinDir, BuildScript))
	if err != nil {
		// meta buildpack 没有 bin/build：不注入
		return nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sh") {
			continue
		}
		ref := "_" + e.Name()
		if !strings.Contains(string(build), ref) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(commonDir, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(target, BinDir, ref), data, fileMode); err != nil {
			return err
		}
	}
	return nil
}

// mergeVendor 把 vendor/<bp>/<version>/ 合并进布局（保留符号链接与权限）。
func mergeVendor(vendorDir, dst string) error {
	groups, err := os.ReadDir(vendorDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, g := range groups {
		if !g.IsDir() {
			continue
		}
		versions, err := os.ReadDir(filepath.Join(vendorDir, g.Name()))
		if err != nil {
			return err
		}
		for _, v := range versions {
			srcDir := filepath.Join(vendorDir, g.Name(), v.Name())
			if !v.IsDir() || !fsutil.Exists(filepath.Join(srcDir, buildpackFile)) {
				continue
			}
			target := filepath.Join(dst, g.Name(), v.Name())
			// 自研组件优先：同名 <bp>/<version> 已在布局里就跳过，
			// 避免 vendor 覆盖源码构建结果（也不重复拷贝）。
			if fsutil.Exists(filepath.Join(target, buildpackFile)) {
				continue
			}
			if err := os.MkdirAll(target, dirMode); err != nil {
				return err
			}
			if err := copyDir(srcDir, target); err != nil {
				return err
			}
		}
	}
	return nil
}

// Args 生成 BUILDPACK_<NAME>_ID/VERSION 参数。
func Args(metas []Meta) [][2]string {
	var out [][2]string
	for _, m := range metas {
		prefix := strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(m.Dir))
		out = append(out, [2]string{"BUILDPACK_" + prefix + "_ID", m.ID})
		out = append(out, [2]string{"BUILDPACK_" + prefix + "_VERSION", m.Version})
	}
	return out
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, dirMode)
		}
		if d.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mode := os.FileMode(fileMode)
		if info.Mode()&execMask != 0 {
			mode = execMode
		}
		if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
			return err
		}
		return os.WriteFile(target, data, mode)
	})
}
