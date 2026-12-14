package materials

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/materials/transport"
	"learn-cnb-paketo/tools/cnb/internal/materials/unpack"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// Material 是一次同步/校验中的物料：清单条目 + 该次请求的配置。
//
// 归档路径、期望哈希、来源、产物状态都从它派生；调用方只持有这个对象，
// 不再把 (asset, platform, bundleDir, lock) 四元组穿到每个函数。
type Material struct {
	// Asset 是清单里的物料声明。
	Asset *manifest.Asset
	// Opts 是本批物料共用的同步配置。
	Opts Options
}

// Ref 返回 id@version。
func (m Material) Ref() manifest.Ref { return m.Asset.Ref() }

// Platform 返回目标平台。
func (m Material) Platform() manifest.Platform { return m.Opts.Platform }

// Locked 返回 lock 里该物料在当前平台的校验信息。
func (m Material) Locked() manifest.LockedSource { return m.Opts.Lock.Source(m.Asset, m.Platform()) }

// IsLocal 表示该平台物料由本地 stage 产出。
func (m Material) IsLocal() bool { return m.Asset.IsLocal(m.Platform()) }

// Sources 返回该平台配置的下载源（含 mirrors）。
func (m Material) Sources() []string { return m.Asset.Sources(m.Platform()) }

// ExpectedFiles 返回该平台声明的产物（相对 binaries 目录）。
func (m Material) ExpectedFiles() []string { return m.Asset.ExpectedPaths(m.Platform()) }

// BinDir 返回解包根目录（<bundle>/<platform>/binaries）。
func (m Material) BinDir() string {
	return protocol.BinariesDir(m.Opts.BundleDir, string(m.Platform()))
}

// ArchivePath 返回该物料在当前平台的归档路径。
func (m Material) ArchivePath() string {
	return protocol.ArchivePath(m.Opts.BundleDir, string(m.Platform()), m.Asset.ID, m.Asset.Version, m.Asset.ArchiveFileName(m.Platform()))
}

// Marker 读取该物料的解包标记；不存在时返回 nil。
func (m Material) Marker() *unpack.Marker {
	return unpack.ReadMarker(m.Opts.BundleDir, m.Platform(), manifest.MustParseRef(m.Ref()))
}

// HasExpectedFiles 判断清单声明的产物是否齐全。
func (m Material) HasExpectedFiles() bool {
	return unpack.HasExpectedFiles(m.Opts.BundleDir, m.Platform(), m.Asset)
}

// Extracted 判断是否已解包且产物齐全。
func (m Material) Extracted() bool {
	return unpack.IsExtracted(m.Opts.BundleDir, m.Platform(), m.Asset, m.Locked().SHA256)
}

// EnsureArchive 确保归档存在且通过 sha256 + size 校验。
// 返回需要回填的 sha256/size（空表示已固定）；写回 lock 由 Sync 统一完成。
func (m Material) EnsureArchive(ctx context.Context) (string, int64, error) {
	dest := m.ArchivePath()
	locked := m.Locked()
	want, wantSize := locked.SHA256, locked.Size
	writable := !m.Opts.Check && !m.Opts.Offline && m.Opts.ManifestPath != ""

	if want == "" {
		if !writable {
			return "", 0, fmt.Errorf("%s: sha256 not pinned", m.Ref())
		}
		// 允许手工预置：归档已在目标位置时直接采用
		if _, err := os.Stat(dest); err == nil {
			return fsutil.SHA256Size(dest)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return "", 0, err
		}
		srcErrs := transport.SourceErrors{}
		for _, url := range m.Sources() {
			if err := m.Opts.Fetch.Download(ctx, url, dest); err != nil {
				srcErrs.Add(url, err)
				continue
			}
			return fsutil.SHA256Size(dest)
		}
		return "", 0, fmt.Errorf("%s: all sources failed%s", m.Ref(), &srcErrs)
	}

	if ok, err := archiveMatches(dest, want, wantSize); err == nil && ok {
		return "", 0, nil
	}
	// 多架构共用同一归档：优先从其它平台的归档复制，避免重复下载
	if m.Asset.MultiArch && m.reuseArchive(want, wantSize) {
		return "", 0, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", 0, err
	}
	srcErrs := transport.SourceErrors{}
	for _, url := range m.Sources() {
		if err := m.Opts.Fetch.Download(ctx, url, dest); err != nil {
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
	return "", 0, fmt.Errorf("%s: all sources failed%s", m.Ref(), &srcErrs)
}

// reuseArchive 从其它平台目录复制同一归档（multi_arch 物料）。
func (m Material) reuseArchive(want string, wantSize int64) bool {
	urls := m.Sources()
	if len(urls) == 0 {
		return false
	}
	dest := m.ArchivePath()
	pattern := filepath.Join(m.Opts.BundleDir, "*", protocol.DirArchives, m.Asset.ID, m.Asset.Version, filepath.Base(urls[0]))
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
