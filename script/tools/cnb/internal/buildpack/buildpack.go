// Package buildpack 读取 buildpack.toml 并生成 builder 所需的布局与参数。
package buildpack

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
func Layout(src, dst string) error {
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
