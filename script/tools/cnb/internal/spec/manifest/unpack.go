package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path/filepath"
)

// Strategy 是解包方式：与 Kind 一一对应，别名（tar.gz）已归一。
// 由 Unpack.Strategy 给出，调用方不再自行解释 Kind。
type Strategy string

const (
	// StrategyFile 是"归档即单文件"（bin）。
	StrategyFile Strategy = "file"
	// StrategyPackage 是"取包内单个文件"（deb、rpm、apk）。
	StrategyPackage Strategy = "package"
	// StrategyTarGz 是 gzip 压缩的 tar。
	StrategyTarGz Strategy = "tgz"
	// StrategyTar 是未压缩的 tar。
	StrategyTar Strategy = "tar"
	// StrategyZip 是 zip 压缩包。
	StrategyZip Strategy = "zip"
)

// Strategy 返回该解包配置对应的解包方式。
func (u Unpack) Strategy() Strategy {
	switch u.Kind.Normalize() {
	case KindBin:
		return StrategyFile
	case KindDeb, KindRPM, KindAPK:
		return StrategyPackage
	case KindTGZ, KindTarGz:
		return StrategyTarGz
	case KindTar:
		return StrategyTar
	case KindZip:
		return StrategyZip
	default:
		return ""
	}
}

// UnpackID 是解包配置的指纹：配置变化时 marker 失效。
func (a Asset) UnpackID() string {
	raw := fmt.Sprintf("%s|%d|%s|%v|%v", a.Unpack.Kind, a.Unpack.Strip, a.Unpack.Dir, a.Unpack.Expect, a.Unpack.Include)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ArchiveFileName 返回归档在 bundle 内的文件名：
// 清单声明的 file → 下载地址的文件名 → id-version-arch.<ext>。
func (a Asset) ArchiveFileName(platform Platform) string {
	if f := a.Platform[string(platform)].ArchiveFile; f != "" {
		return f
	}
	if raw, ok := a.URL(platform); ok {
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			return filepath.Base(u.Path)
		}
	}
	// 没有 url / file 时只能自己起名（仅 local 来源会走到；它不读归档）。
	return a.ID + "-" + a.Version + "-" + platform.Arch()
}
