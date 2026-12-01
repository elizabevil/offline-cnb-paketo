package container

import "strings"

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
