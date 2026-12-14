package container

import (
	"errors"
	"fmt"
	"strings"
)

const (
	mountFlag             = "--mount"
	mountFlagPrefix       = "--mount="
	mountFieldType        = "type"
	mountFieldSource      = "source"
	mountFieldSourceShort = "src"
	mountFieldTarget      = "target"
	mountFieldTargetDst   = "dst"
	mountFieldTargetDest  = "destination"
	mountFieldReadOnly    = "readonly"
)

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

// ParseMountArgs 把 --mount 参数解析为结构化 Mount。
func ParseMountArgs(args []string) ([]Mount, error) {
	var out []Mount
	for i := 0; i < len(args); i++ {
		var spec string
		switch {
		case args[i] == mountFlag:
			i++
			if i >= len(args) {
				return nil, errors.New("--mount requires a value")
			}
			spec = args[i]
		case strings.HasPrefix(args[i], mountFlagPrefix):
			spec = strings.TrimPrefix(args[i], mountFlagPrefix)
		default:
			return nil, fmt.Errorf("unsupported mount argument %q", args[i])
		}
		m, err := parseMountSpec(spec)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func parseMountSpec(spec string) (Mount, error) {
	var m Mount
	for field := range strings.SplitSeq(spec, ",") {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			if field == mountFieldReadOnly {
				m.ReadOnly = true
				continue
			}
			return Mount{}, fmt.Errorf("invalid mount field %q", field)
		}
		switch key {
		case mountFieldType:
			m.Type = value
		case mountFieldSource, mountFieldSourceShort:
			m.Source = value
		case mountFieldTarget, mountFieldTargetDst, mountFieldTargetDest:
			m.Target = value
		case mountFieldReadOnly:
			m.ReadOnly = value == "true" || value == "1"
		default:
			return Mount{}, fmt.Errorf("unsupported mount field %q", key)
		}
	}
	if m.Type == "" {
		m.Type = MountTypeBind
	}
	if m.Target == "" {
		return Mount{}, errors.New("mount target is required")
	}
	if m.Source == "" {
		return Mount{}, errors.New("mount source is required")
	}
	return m, nil
}
