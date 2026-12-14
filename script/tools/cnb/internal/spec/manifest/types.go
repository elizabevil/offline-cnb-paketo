// Package manifest 定义物料清单 assets.toml 的结构、解析与校验；
// assets.lock.toml 只固定 sha256/size，见 Lock。
package manifest

import "strings"

// 物料来源类型。
const (
	// KindLocal 表示来源是本地文件。
	KindLocal = "local"
)

// 语义别名：让函数签名自解释，且与 string 互通、无需类型转换。
type (
	// ID 是物料标识（如 lifecycle）。
	ID = string
	// Version 是物料版本（如 0.21.29）。
	Version = string
	// Ref 是 id@version 形式的引用。
	Ref = string
)

// Manifest 是 assets.toml（物料清单）的完整结构。
type Manifest struct {
	Schema int     `toml:"schema"`
	Meta   Meta    `toml:"meta"`
	Bundle Bundle  `toml:"bundle"`
	Assets []Asset `toml:"asset"`
}

// Bundle declares where unpacked materials are stored.
type Bundle struct {
	// Path is the bundle directory, relative to the manifest location.
	Path string `toml:"path"`
	// Layout is the directory layout inside the bundle:
	// arch-first (default) or kind-first.
	Layout string `toml:"layout"`
}

// Meta 记录清单的来源与平台范围。
type Meta struct {
	Name        string   `toml:"name"`
	Description string   `toml:"description"`
	Provenance  string   `toml:"provenance"`
	CapturedAt  string   `toml:"captured_at"`
	Platforms   []string `toml:"platforms"`
}

// Asset 是一条物料定义。
type Asset struct {
	ID      string `toml:"id"`
	Version string `toml:"version"`
	Default bool   `toml:"default"`
	// MultiArch 表示所有平台共用同一个归档（如官方多架构 release 包）。
	MultiArch bool `toml:"multi_arch,omitempty"`

	Info     Info              `toml:"info"`
	Unpack   Unpack            `toml:"unpack"`
	Platform map[string]Source `toml:"platform"`
}

// Info 是元信息，不参与构建。
type Info struct {
	Name     string `toml:"name"`
	Homepage string `toml:"homepage"`
	License  string `toml:"license"`
}

// Kind 是解包方式，属于清单协议的一部分。
type Kind string

// 支持的解包方式。
const (
	// KindTGZ 是 gzip 压缩的 tar。
	KindTGZ Kind = "tgz"
	// KindTarGz 是 KindTGZ 的别名写法。
	KindTarGz Kind = "tar.gz"
	// KindTar 是未压缩的 tar。
	KindTar Kind = "tar"
	// KindZip 是 zip 压缩包。
	KindZip Kind = "zip"
	// KindBin 是单文件二进制。
	KindBin Kind = "bin"
	// KindDeb 是 Debian 包，取包内单个文件。
	KindDeb Kind = "deb"
	// KindRPM 是 RPM 包，取包内单个文件。
	KindRPM Kind = "rpm"
	// KindAPK 是 Alpine apk 包，取包内单个文件。
	KindAPK Kind = "apk"
	// KindHTTP 是下载源类型（默认）。
	KindHTTP = "http"
	// KindOCI 是 OCI 镜像来源。
	KindOCI = "oci"
)

// Normalize 统一大小写与空白。
func (k Kind) Normalize() Kind {
	return Kind(strings.ToLower(strings.TrimSpace(string(k))))
}

// Extension 返回归档扩展名；未知类型返回空（不猜）。
func (k Kind) Extension() string {
	switch k.Normalize() {
	case KindTGZ, KindTarGz:
		return ".tgz"
	case KindTar:
		return ".tar"
	case KindZip:
		return ".zip"
	case KindDeb:
		return ".deb"
	case KindRPM:
		return ".rpm"
	case KindAPK:
		return ".apk"
	default:
		return ""
	}
}

// Unpack 描述如何解包；Dir 支持 ${version}。
type Unpack struct {
	// Include 是解压白名单（通配符）；为空表示全部。
	Include []string `toml:"include,omitempty"`
	Kind    Kind     `toml:"kind"`
	Strip   int      `toml:"strip"`
	// Dir 是解包目录（可含 ${version}）；必填。
	Dir    string   `toml:"dir"`
	Expect []string `toml:"expect"`
}

// Source 是某平台的下载源。
// Source 描述某平台物料的来源。
type Source struct {
	// Kind 为 KindHTTP（默认）、KindLocal 或 KindOCI。
	Kind string `toml:"kind,omitempty"`
	// Image 是 oci 来源的镜像引用。
	Image string `toml:"image,omitempty"`
	// ArchiveFile 是归档文件名；为空时从 URL 推导。
	ArchiveFile string `toml:"file,omitempty"`
	// URL 是 http 来源地址，允许唯一占位符 ${version}。
	URL string `toml:"url,omitempty"`
	// Mirrors 是可选的回退源，仅在传输/HTTP 错误时尝试。
	Mirrors []string `toml:"mirrors,omitempty"`
	// Source 是 local 来源路径，相对物料清单所在目录。
	Source string `toml:"source,omitempty"`
	// Recipe 是 local 来源的构建命令（可选，便于复现）。
	Recipe string `toml:"recipe,omitempty"`
}

// Ref 返回 "id@version"。
