package materials

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/materials/transport"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// archivePath 返回该物料在当前 target 平台下的归档路径。
func (o Options) archivePath(a *manifest.Asset) string {
	return archivePath(o.BundleDir, o.Platform, a)
}

// ensureArchive 确保归档存在且通过 sha256 + size 校验。
// 返回需要回填的 sha256/size（空表示已固定）；写回 lock 由 Sync 统一完成。
func (o Options) ensureArchive(ctx context.Context, a *manifest.Asset) (string, int64, error) {
	dest := o.archivePath(a)
	locked := o.Lock.Source(a, o.Platform)
	want, wantSize := locked.SHA256, locked.Size
	writable := !o.Check && !o.Offline && o.ManifestPath != ""

	if want == "" {
		if !writable {
			return "", 0, fmt.Errorf("%s: sha256 not pinned", a.Ref())
		}
		// 允许手工预置：归档已在目标位置时直接采用
		if _, err := os.Stat(dest); err == nil {
			sha, size, err := fsutil.SHA256Size(dest)
			if err != nil {
				return "", 0, err
			}
			return sha, size, nil
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return "", 0, err
		}
		srcErrs := transport.SourceErrors{}
		for _, url := range a.Sources(o.Platform) {
			if err := o.Fetch.Download(ctx, url, dest); err != nil {
				srcErrs.Add(url, err)
				continue
			}
			sha, size, err := fsutil.SHA256Size(dest)
			if err != nil {
				return "", 0, err
			}
			return sha, size, nil
		}
		return "", 0, fmt.Errorf("%s: all sources failed%s", a.Ref(), srcErrs)
	}

	if ok, err := archiveMatches(dest, want, wantSize); err == nil && ok {
		return "", 0, nil
	}
	// 多架构共用同一归档：优先从其它平台的归档复制，避免重复下载
	if a.MultiArch && o.reuseArchive(a, want, wantSize) {
		return "", 0, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", 0, err
	}
	srcErrs := transport.SourceErrors{}
	for _, url := range a.Sources(o.Platform) {
		if err := o.Fetch.Download(ctx, url, dest); err != nil {
			srcErrs.Add(url, err)
			continue
		}
		ok, err := archiveMatches(dest, want, wantSize)
		if err != nil {
			return "", 0, err
		}
		if ok {
			return "", 0, nil
		}
	}
	return "", 0, fmt.Errorf("%s: all sources failed%s", a.Ref(), srcErrs)
}

// archiveMatches 校验归档的哈希与大小是否与期望一致。
func archiveMatches(path, want string, wantSize int64) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return false, nil
	}
	if wantSize > 0 && st.Size() != wantSize {
		return false, nil
	}
	got, _, err := fsutil.SHA256Size(path)
	if err != nil {
		return false, err
	}
	return got == want, nil
}

// reuseArchive 从其它平台目录复制同一归档（multi_arch 物料）。
func (o Options) reuseArchive(a *manifest.Asset, want string, wantSize int64) bool {
	urls := a.Sources(o.Platform)
	if len(urls) == 0 {
		return false
	}
	dest := o.archivePath(a)
	pattern := filepath.Join(o.BundleDir, "*", protocol.DirArchives, a.ID, a.Version, filepath.Base(urls[0]))
	matches, _ := filepath.Glob(pattern)
	for _, src := range matches {
		if src == dest {
			continue
		}
		if ok, _ := archiveMatches(src, want, wantSize); !ok {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return false
		}
		if err := fsutil.CopyExec(src, dest); err != nil {
			return false
		}
		return true
	}
	return false
}
