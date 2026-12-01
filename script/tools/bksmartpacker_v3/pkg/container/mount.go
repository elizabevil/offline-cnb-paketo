package container

import "strings"

// spec 生成 --mount 参数值。
func (m Mount) spec() string {
	parts := []string{"type=" + m.Type, "source=" + m.Source, "target=" + m.Target}
	if m.ReadOnly {
		parts = append(parts, "readonly")
	}
	return strings.Join(parts, ",")
}

// MountArgs 生成 --mount 参数对，供调用方复用。
func MountArgs(m Mount) []string {
	return []string{"--mount", m.spec()}
}
