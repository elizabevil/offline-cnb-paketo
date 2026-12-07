package materials

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// Layout 是 bundle 的目录规范（与 script/lib/common.sh 产出一致）：
//
//	<platform>/archives/<id>/<version>/<basename(url)>   原始归档
//	<platform>/binaries/<extract_to>/                   解包产物
//	<platform>/binaries/.meta/<id>@<version>.sha256     解包标记
//
// 路径计算只在本文件；marker 的读写在 marker.go。
func archivesDir(bundleDir string, platform manifest.Platform) string {
	return filepath.Join(bundleDir, string(platform), DirArchives)
}

// BinariesDir 是 bundle 下的二进制物料目录名。
const BinariesDir = "binaries"

func binariesDir(bundleDir string, platform manifest.Platform) string {
	return filepath.Join(bundleDir, string(platform), DirBinaries)
}

func markerPath(bundleDir string, platform manifest.Platform, ref manifest.AssetRef) string {
	return filepath.Join(binariesDir(bundleDir, platform), DirMeta, ref.String()+MarkerSuffix)
}

func archivePath(bundleDir string, platform manifest.Platform, a *manifest.Asset) string {
	src := a.Platform[string(platform)]
	name := src.File
	if name == "" {
		raw, _ := a.URL(platform)
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			name = filepath.Base(u.Path)
		}
	}
	if name == "" || name == "." || name == "/" {
		name = a.ID + "-" + a.Version + "-" + manifest.ArchOf(platform) + manifest.NormalizeKind(a.Unpack.Kind).Extension()
	}
	return filepath.Join(archivesDir(bundleDir, platform), a.ID, a.Version, name)
}

// markerMatches reports whether the unpack marker matches the locked hash.
func markerMatches(bundleDir string, platform manifest.Platform, a *manifest.Asset, want string) bool {
	data, err := os.ReadFile(markerPath(bundleDir, platform, manifest.MustParseRef(a.Ref())))
	if err != nil {
		return false
	}
	recorded := strings.TrimSpace(string(data))
	if want == "" {
		return recorded == MarkerUnpinned
	}
	return recorded == want
}

// hasExpectedFiles 判断清单声明的产物是否齐全。
func hasExpectedFiles(bundleDir string, platform manifest.Platform, a *manifest.Asset) bool {
	base := binariesDir(bundleDir, platform)
	for _, rel := range a.ExpectedPaths(platform) {
		if !fsutil.Exists(filepath.Join(base, rel)) {
			return false
		}
	}
	return true
}

// isExtracted reports whether the material is unpacked and complete.
func isExtracted(bundleDir string, platform manifest.Platform, a *manifest.Asset, want string) bool {
	return markerMatches(bundleDir, platform, a, want) && hasExpectedFiles(bundleDir, platform, a)
}
