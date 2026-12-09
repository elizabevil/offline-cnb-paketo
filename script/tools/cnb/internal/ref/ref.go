// Package ref 集中实现镜像引用与归档路径的命名规则。
//
// 规则见 docs/design/base/protocol/PRT-004-pipeline-protocol.md §六：
//
//	镜像引用   <registry>/<project>/<image-id>:<arch>-<variant>-<libc>
//	归档文件   bundle/<platform>/images/<image-id>-<variant>.tar
//	归档校验   bundle/<platform>/images/<image-id>-<variant>.tar.sha256
//
// 配置里不出现这些字面量；下游按名引用。
package ref

import (
	"path/filepath"
	"strings"
)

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

// Image 按规则拼出一条完整镜像引用。
func Image(r Parts) string {
	var b strings.Builder
	if r.Registry != "" {
		b.WriteString(r.Registry)
		b.WriteByte('/')
	}
	b.WriteString(r.Project)
	b.WriteByte('/')
	b.WriteString(r.ID)
	b.WriteString(":")
	b.WriteString(r.Arch)
	b.WriteByte('-')
	b.WriteString(r.Variant)
	b.WriteByte('-')
	b.WriteString(r.Libc)
	return b.String()
}

// Tag 是镜像引用的 tag 部分：<arch>-<variant>-<libc>。
func Tag(arch, variant, libc string) string {
	return arch + "-" + variant + "-" + libc
}

// ArtifactName 是归档文件名：<image-id>-<variant>.tar。
//
// 变体必须进名字：同一 image id 在不同变体下产出不同的归档。
func ArtifactName(id, variant string) string {
	return id + "-" + variant + ".tar"
}

// ArtifactPath 是归档在 bundle 内的完整路径。
func ArtifactPath(bundleDir, platform, id, variant string) string {
	return filepath.Join(bundleDir, platform, "images", ArtifactName(id, variant))
}

// ArtifactChecksumPath 是归档校验和文件的路径。
func ArtifactChecksumPath(bundleDir, platform, id, variant string) string {
	return ArtifactPath(bundleDir, platform, id, variant) + ".sha256"
}
