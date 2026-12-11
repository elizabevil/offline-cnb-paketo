package protocol

import (
	"path/filepath"
	"strings"
)

// 镜像引用与归档命名规则（PRT-004 §六）：
//
//	镜像引用   <registry>/<project>/<image-id>:<arch>-<variant>-<libc>
//	归档路径   <outdir>/<artifact>（outdir 由配置给出）
//	归档校验   同上 + .sha256
//
// 配置里不出现这些字面量；下游按名引用。

// 归档格式名：跨包共用的词汇（container 的导出格式、imagefmt 的读写格式）。
const (
	// FormatDockerArchive 是 docker 兼容的归档格式（tarball：manifest.json + 层 tar）。
	FormatDockerArchive = "docker-archive"
)

// Parts 是一条镜像引用的各部分。
type Parts struct {
	// Registry 是仓库前缀，如 localhost。
	Registry string
	// Project 是项目名（镜像路径的第一段）。
	Project string
	// Name 是可选的完整仓库路径（含命名空间）；留空时用 Project/ID。
	Name string
	// ID 是逻辑镜像 id。
	ID string
	// Arch 是架构，如 amd64 / arm64。
	Arch string
	// Variant 是变体名。
	Variant string
	// Libc 是 C 运行库。
	Libc string
	// Tag 是可选的 tag 覆盖；留空时用 <arch>-<variant>-<libc>。
	Tag string
}

// Image 返回该 Parts 对应的完整镜像引用。
func (r Parts) Image() string {
	var b strings.Builder
	if r.Registry != "" {
		b.WriteString(r.Registry)
		b.WriteByte('/')
	}
	if r.Name != "" {
		b.WriteString(r.Name)
	} else {
		b.WriteString(r.Project)
		b.WriteByte('/')
		b.WriteString(r.ID)
	}
	b.WriteByte(':')
	if r.Tag != "" {
		b.WriteString(r.Tag)
	} else {
		b.WriteString(Tag(r.Arch, r.Variant, r.Libc))
	}
	return b.String()
}

// Tag 是镜像引用的 tag 部分：<arch>-<variant>-<libc>。
func Tag(arch, variant, libc string) string {
	return arch + "-" + variant + "-" + libc
}

// ArtifactPath 返回归档文件的完整路径：<outdir>/<fileName>。
//
// 目录由配置的 outdir 决定（协议不写死位置），这里只负责拼接文件名。
func ArtifactPath(outDir, fileName string) string {
	return filepath.Join(outDir, fileName)
}

// ChecksumPath 返回归档校验和文件的路径。
func ChecksumPath(archive string) string { return archive + ChecksumSuffix }
