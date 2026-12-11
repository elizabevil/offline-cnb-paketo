package protocol

import "path/filepath"

// bundle 目录规范（与 script/lib/common.sh 产出一致）：
//
//	<platform>/archives/<id>/<version>/<basename(url)>   原始归档
//	<platform>/binaries/<extract_to>/                   解包产物
//	<platform>/binaries/.meta/<id>@<version>.sha256     解包标记
//
// 镜像归档的目录由配置给出（[[images.outputs]].outdir），协议不写死位置。
const (
	// DirArchives 保存下载的原始归档。
	DirArchives = "archives"
	// DirBinaries 保存解包后的产物。
	DirBinaries = "binaries"
	// DirMeta 保存解包标记。
	DirMeta = ".meta"

	// Sha256Suffix 是 sha256 校验和的通用后缀（sha256sum 约定）。
	Sha256Suffix = ".sha256"
	// ChecksumSuffix 是镜像归档校验和文件的后缀。
	ChecksumSuffix = Sha256Suffix
	// MarkerSuffix 是物料解包标记的后缀（历史约定，与 ChecksumSuffix 同值）。
	MarkerSuffix = Sha256Suffix

	// SyncSuffix 是同步标记（JSON）的后缀，与 MarkerSuffix 区分。
	SyncSuffix = ".sync.json"
)

// ArchivesDir 返回 <bundle>/<platform>/archives。
func ArchivesDir(bundleDir, platform string) string {
	return filepath.Join(bundleDir, platform, DirArchives)
}

// BinariesDir 返回 <bundle>/<platform>/binaries。
func BinariesDir(bundleDir, platform string) string {
	return filepath.Join(bundleDir, platform, DirBinaries)
}

// ExtractedDir 返回一个物料解包后的目录：<platform>/binaries/<extract_to>。
func ExtractedDir(bundleDir, platform, extractTo string) string {
	return filepath.Join(BinariesDir(bundleDir, platform), extractTo)
}

// ArchivePath 返回原始归档路径：<platform>/archives/<id>/<version>/<fileName>。
func ArchivePath(bundleDir, platform, assetID, version, fileName string) string {
	return filepath.Join(ArchivesDir(bundleDir, platform), assetID, version, fileName)
}

// MarkerPath 返回解包标记路径：<platform>/binaries/.meta/<ref>.sha256。
//
// 这是 legacy 标记：内容是归档的 sha256（纯文本）。
func MarkerPath(bundleDir, platform, ref string) string {
	return filepath.Join(BinariesDir(bundleDir, platform), DirMeta, ref+MarkerSuffix)
}

// SyncPath 返回同步标记路径：<platform>/binaries/.meta/<ref>.sync.json。
//
// 内容是 JSON（解包指纹与产物清单）——与 legacy 的 .sha256 是两个文件，
// 不能写在一起：legacy 存的是纯 sha256，被 JSON 覆盖就没法再比对哈希。
func SyncPath(bundleDir, platform, ref string) string {
	return filepath.Join(BinariesDir(bundleDir, platform), DirMeta, ref+SyncSuffix)
}
