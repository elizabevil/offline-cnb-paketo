package buildpack

import (
	"maps"
	"os"
	"regexp"
	"strings"
)

var (
	idLine      = regexp.MustCompile(`^\s*id\s*=\s*"([^"]+)"\s*$`)
	versionLine = regexp.MustCompile(`^(\s*version\s*=\s*")([^"]+)("\s*)$`)
)

// SyncOrder 用 buildpack.toml 的版本更新 order.toml，保留原有注释与结构。
// extra 用于 asset 提供的 buildpack（如 procfile），未命中时保持原样。
func SyncOrder(path string, metas []Meta, extra map[string]string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	known := map[string]string{}
	for _, m := range metas {
		known[m.ID] = m.Version
	}
	maps.Copy(known, extra)
	lines := strings.Split(string(data), "\n")
	changed := false
	var current string
	for i, line := range lines {
		if m := idLine.FindStringSubmatch(line); m != nil {
			current = m[1]
			continue
		}
		if current == "" {
			continue
		}
		m := versionLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if v, ok := known[current]; ok && v != m[2] {
			lines[i] = m[1] + v + m[3]
			changed = true
		}
		current = ""
	}
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")), fileMode)
}
