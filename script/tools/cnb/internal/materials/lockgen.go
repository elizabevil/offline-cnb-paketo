package materials

import (
	"context"
	"fmt"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/lock"
	cnblog "learn-cnb-paketo/tools/cnb/internal/log"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// Generate 根据清单生成/刷新 assets.lock.toml。
// 已存在且校验通过的归档会被直接采用，不重复下载。
func Generate(m *manifest.File, lf *manifest.LockFile, ids []string, opts Options) error {
	if lf == nil || opts.LockFilePath == "" {
		return fmt.Errorf("缺少 lock 文件路径")
	}
	assets, err := m.Select(ids)
	if err != nil {
		return err
	}
	for i := range assets {
		a := &assets[i]
		for _, p := range m.Meta.Platforms {
			platform := lock.Platform(p)
			src, err := lockedSourceFor(a, platform, opts)
			if err != nil {
				return err
			}
			lf.Set(a, p, src)
		}
	}
	pruneStale(lf, m)
	lf.Manifest.SHA256 = opts.ManifestHash
	cnblog.Info("lock written", "path", opts.LockFilePath)
	return manifest.SaveLockFile(opts.LockFilePath, lf)
}

// pruneStale 剪除清单中已不存在的条目。
// 改名或删除 asset 后，lock 里残留的旧条目会被去掉，
// 不必再手工删 lock 全量重建。
func pruneStale(lf *manifest.LockFile, m *manifest.File) {
	keep := make(map[string]bool, len(m.Assets))
	for _, a := range m.Assets {
		keep[a.ID+"@"+a.Version] = true
	}
	kept := lf.Locked[:0]
	for _, e := range lf.Locked {
		if keep[e.ID+"@"+e.Version] {
			kept = append(kept, e)
		}
	}
	lf.Locked = kept
}

// lockedSourceFor 计算某平台在 lock 中应有的条目。
func lockedSourceFor(a *manifest.Asset, platform lock.Platform, opts Options) (manifest.LockedSource, error) {
	binDir := binariesDir(opts.BundleDir, platform)
	if a.IsLocal(platform) {
		rel := a.ExpectedPaths(platform)[0]
		sha, _, err := fileDigest(filepath.Join(binDir, rel))
		if err != nil {
			return manifest.LockedSource{}, fmt.Errorf("%s[%s]: 计算本地产物哈希失败: %w", a.Ref(), platform, err)
		}
		return manifest.LockedSource{SHA256: sha}, nil
	}

	// 按来源类型解析（http/local/oci），必须与 dest 的平台一致，
	// 否则多平台锁定会交叉下载（把 amd64 归档写进 arm64 路径）。
	opts.Platform = platform
	resolver, err := resolverFor(a, platform)
	if err != nil {
		return manifest.LockedSource{}, err
	}
	art, err := resolver.Resolve(context.Background(), a, opts)
	if err != nil {
		return manifest.LockedSource{}, err
	}
	url, _ := a.URL(platform)
	return manifest.LockedSource{URL: url, SHA256: art.SHA256, Size: art.Size}, nil
}
