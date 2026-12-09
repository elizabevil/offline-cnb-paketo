package materials

import (
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// bundle 目录规范定义在 protocol 包（与 script/lib/common.sh 一致）；
// 本文件只做类型适配，marker 的读写在 marker.go。
func binariesDir(bundleDir string, platform manifest.Platform) string {
	return protocol.BinariesDir(bundleDir, string(platform))
}

func markerPath(bundleDir string, platform manifest.Platform, ref manifest.AssetRef) string {
	return protocol.MarkerPath(bundleDir, string(platform), ref.String())
}

func archivePath(bundleDir string, platform manifest.Platform, a *manifest.Asset) string {
	return protocol.ArchivePath(bundleDir, string(platform), a.ID, a.Version, a.ArchiveFileName(platform))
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
