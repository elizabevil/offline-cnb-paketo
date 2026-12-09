package protocol

import (
	"path/filepath"
	"strings"
)

// 镜像引用与归档命名规则（PRT-004 §六）：
//
//	镜像引用   <registry>/<project>/<image-id>:<arch>-<variant>-<libc>
//	归档路径   bundle/<platform>/images/<[[images]].artifact 展开值>
//	归档校验   同上 + .sha256
//
// 配置里不出现这些字面量；下游按名引用。

// Parts 是一条镜像引用的各部分。
type Parts struct {
	// Registry 是仓库前缀，如 localhost。
	Registry string
	// Project 是项目名（镜像路径的第一段）。
	Project string
	// ID 是逻辑镜像 id。
	ID string
	// Arch 是架构，如 amd64 / arm64。
	Arch string
	// Variant 是变体名。
	Variant string
	// Libc 是 C 运行库。
	Libc string
}

// Image 返回该 Parts 对应的完整镜像引用。
func (r Parts) Image() string {
	var b strings.Builder
	if r.Registry != "" {
		b.WriteString(r.Registry)
		b.WriteByte('/')
	}
	b.WriteString(r.Project)
	b.WriteByte('/')
	b.WriteString(r.ID)
	b.WriteByte(':')
	b.WriteString(Tag(r.Arch, r.Variant, r.Libc))
	return b.String()
}

// Tag 是镜像引用的 tag 部分：<arch>-<variant>-<libc>。
func Tag(arch, variant, libc string) string {
	return arch + "-" + variant + "-" + libc
}

// ArtifactPath 返回归档在 bundle 内的完整路径。
//
// 归档名来自契约的 [[images]].artifact（展开变体占位符后），这里只负责
// bundle/<platform>/images/ 这一段目录，不再从 id 重新推导名字。
func ArtifactPath(bundleDir, platform, fileName string) string {
	return filepath.Join(bundleDir, platform, DirImages, fileName)
}

// ChecksumPath 返回归档校验和文件的路径。
func ChecksumPath(archive string) string { return archive + ChecksumSuffix }
