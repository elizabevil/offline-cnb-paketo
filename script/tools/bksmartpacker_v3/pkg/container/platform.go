package container

import "strings"

// Platform 描述镜像或容器所在的平台。
//
// 多架构清单（manifest list）没有单一平台，对应字段为空。
type Platform struct {
	OS   string
	Arch string
}

// Valid 表示平台是否可确定。
func (p Platform) Valid() bool { return p.OS != "" && p.Arch != "" }

// Slash 返回 linux/amd64 形式（podman/docker --platform 用）。
func (p Platform) Slash() string { return p.OS + "/" + p.Arch }

// PlatformSlash 把 linux-amd64 转成 linux/amd64。
func PlatformSlash(platform string) string {
	return strings.ReplaceAll(platform, "-", "/")
}

// SplitPlatform 拆分 os/arch，兼容 / 与 -。
func SplitPlatform(p string) (string, string) {
	if osName, arch, ok := strings.Cut(p, "/"); ok {
		return osName, arch
	}
	if osName, arch, ok := strings.Cut(p, "-"); ok {
		return osName, arch
	}
	return "linux", p
}
