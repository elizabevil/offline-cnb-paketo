package pipeline

import (
	"github.com/pelletier/go-toml/v2"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// knownKeys 是当前支持的顶层键。
//
// 注意：这里必须是**顶层**键名；FieldMetadata / FieldVariants 等常量是
// 「字段路径」（metadata.name / project.variants），不能直接复用。
var knownKeys = map[string]bool{
	"apiVersion": true, "kind": true, "metadata": true,
	"project": true, "base": true, "variants": true,
	"images": true, "stages": true,
}

// Parse 解析流水线配置；未知顶层键以 Warn 返回。
func Parse(data []byte) (*File, []errs.Warning, error) {
	var f File
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, nil, err
	}
	// 基础镜像的平台键直接写在表里（如 linux-amd64 = "…"），go-toml 不会把
	// 它们收进嵌套 map，这里从原始表里取出来。
	var raw map[string]any
	var out []errs.Warning
	if err := toml.Unmarshal(data, &raw); err == nil {
		for k := range raw {
			if !knownKeys[k] {
				out = append(out, errs.Warning{Path: k, Message: "unknown top-level key in pipeline"})
			}
		}
		f.Base = collectBases(raw["base"])
	}
	return &f, out, nil
}

// collectBases 从原始表里收集基础镜像的平台键。
func collectBases(raw any) map[string]Base {
	out := map[string]Base{}
	table, ok := raw.(map[string]any)
	if !ok {
		return out
	}
	for name, value := range table {
		fields, ok := value.(map[string]any)
		if !ok {
			continue
		}
		b := Base{}
		if v, ok := fields["multi_arch"].(bool); ok {
			b.MultiArch = v
		}
		if v, ok := fields["image"].(string); ok {
			b.Image = v
		}
		for key, item := range fields {
			switch key {
			case "multi_arch", "image", "platform":
				continue
			}
			if sv, ok := item.(string); ok {
				if b.Platform == nil {
					b.Platform = map[string]string{}
				}
				b.Platform[key] = sv
			}
		}
		out[name] = b
	}
	return out
}
