package materials

import (
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// bundle 目录规范定义在 protocol 包（与 script/lib/common.sh 一致）；
// 本文件只做类型适配；解包与 marker 在 unpack 包。
func binariesDir(bundleDir string, platform manifest.Platform) string {
	return protocol.BinariesDir(bundleDir, string(platform))
}

func archivePath(bundleDir string, platform manifest.Platform, a *manifest.Asset) string {
	return protocol.ArchivePath(bundleDir, string(platform), a.ID, a.Version, a.ArchiveFileName(platform))
}
