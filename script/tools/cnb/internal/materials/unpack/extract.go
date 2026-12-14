package unpack

import (
	"fmt"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/archive"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// Extract 按 kind 解包，返回解出的文件列表。
func Extract(a *manifest.Asset, src, binDir string, platform manifest.Platform) ([]string, error) {
	dest := filepath.Join(binDir, a.Dir())
	if err := os.MkdirAll(dest, fsutil.DirMode); err != nil {
		return nil, err
	}
	opts := archive.Options{Strip: a.Unpack.Strip, Include: a.Unpack.Include}
	switch a.Unpack.Strategy() {
	case manifest.StrategyFile:
		// expect 是相对 binaries/ 的完整路径（含 dir 前缀）
		rel := a.ExpectedPaths(platform)[0]
		target := filepath.Join(binDir, rel)
		if err := os.MkdirAll(filepath.Dir(target), fsutil.DirMode); err != nil {
			return nil, err
		}
		if err := fsutil.CopyExec(src, target); err != nil {
			return nil, err
		}
		return []string{rel}, nil
	case manifest.StrategyPackage:
		rel := a.ExpectedPaths(platform)[0]
		if err := archive.ExtractPackageFile(src, filepath.Join(binDir, rel), filepath.Base(rel), string(a.Unpack.Kind)); err != nil {
			return nil, err
		}
		return []string{rel}, nil
	case manifest.StrategyTarGz:
		return archive.ExtractTarGz(src, dest, opts)
	case manifest.StrategyTar:
		return archive.ExtractTar(src, dest, opts)
	case manifest.StrategyZip:
		return archive.ExtractZip(src, dest, opts)
	default:
		return nil, fmt.Errorf("unsupported kind %q", a.Unpack.Kind)
	}
}

// CleanTarget 删除该物料的解包目标。
func CleanTarget(a *manifest.Asset, binDir string, platform manifest.Platform) error {
	if a.Unpack.Strategy() == manifest.StrategyFile {
		rel := a.ExpectedPaths(platform)[0]
		if err := os.Remove(filepath.Join(binDir, rel)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return os.RemoveAll(filepath.Join(binDir, a.Dir()))
}
