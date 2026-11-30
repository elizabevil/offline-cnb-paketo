package materials

import (
	"fmt"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/archive"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/lock"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// extractAsset 按 kind 解包，返回解出的文件列表。
func extractAsset(a *lock.Asset, src, binDir string, platform lock.Platform) ([]string, error) {
	dest := filepath.Join(binDir, a.Dir())
	if err := os.MkdirAll(dest, fsutil.DirMode); err != nil {
		return nil, err
	}
	opts := archive.Options{Strip: a.Unpack.Strip, Include: a.Unpack.Include}
	switch manifest.NormalizeKind(a.Unpack.Kind) {
	case lock.KindBin:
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
	case lock.KindDeb, lock.KindRPM, lock.KindAPK:
		rel := a.ExpectedPaths(platform)[0]
		if err := archive.ExtractPackageFile(src, filepath.Join(binDir, rel), filepath.Base(rel), string(a.Unpack.Kind)); err != nil {
			return nil, err
		}
		return []string{rel}, nil
	case lock.KindTGZ, lock.KindTarGz:
		return archive.ExtractTarGz(src, dest, opts)
	case lock.KindZip:
		return archive.ExtractZip(src, dest, opts)
	default:
		return nil, fmt.Errorf("unsupported kind %q", a.Unpack.Kind)
	}
}
