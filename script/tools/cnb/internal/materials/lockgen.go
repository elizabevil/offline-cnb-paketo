package materials

import (
	"context"
	"fmt"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	cnblog "learn-cnb-paketo/tools/cnb/internal/log"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// Generate 根据清单生成/刷新 assets.manifest.toml。
// 已存在且校验通过的归档会被直接采用，不重复下载。
func Generate(m *manifest.Manifest, lf *manifest.Lock, ids []string, opts Options) error {
	if lf == nil || opts.LockPath == "" {
		return fmt.Errorf("缺少 lock 文件路径")
	}
	assets, err := m.Select(ids)
	if err != nil {
		return err
	}
	for i := range assets {
		a := &assets[i]
		for _, p := range m.Meta.Platforms {
			platform := manifest.Platform(p)
			src, err := resolveSource(a, platform, opts)
			if err != nil {
				return err
			}
			lf.Set(a, p, src)
		}
	}
	lf.Prune(m)
	lf.Manifest.SHA256 = opts.ManifestHash
	cnblog.Info("lock written", "path", opts.LockPath)
	return manifest.SaveLockFile(opts.LockPath, lf)
}

// resolveSource 解析某平台应有的来源：已有归档直接取，否则下载并算出哈希。
func resolveSource(a *manifest.Asset, platform manifest.Platform, opts Options) (manifest.LockedSource, error) {
	binDir := binariesDir(opts.BundleDir, platform)
	if a.IsLocal(platform) {
		rel := a.ExpectedPaths(platform)[0]
		sha, _, err := fsutil.SHA256Size(filepath.Join(binDir, rel))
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
