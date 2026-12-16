package model

import "strings"

// Platform 是平台（os/arch）。
// 领域内部唯一表示；只在 CLI 边界与容器 CLI 参数上用字符串。
type Platform struct {
	OS   string
	Arch string
}

// Valid 表示平台已指定。
func (p Platform) Valid() bool { return p.OS != "" && p.Arch != "" }

// Slash 返回 linux/amd64 形式（podman/docker --platform 用）。
func (p Platform) Slash() string { return p.OS + "/" + p.Arch }

// ParsePlatform 解析 os/arch，兼容 / 与 -；空串返回零值。
func ParsePlatform(s string) Platform {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return Platform{}
	case strings.Contains(s, "/"):
		osName, arch, _ := strings.Cut(s, "/")
		return Platform{OS: osName, Arch: arch}
	case strings.Contains(s, "-"):
		osName, arch, _ := strings.Cut(s, "-")
		return Platform{OS: osName, Arch: arch}
	default:
		return Platform{OS: "linux", Arch: s}
	}
}
