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
	// 再解一次到原始表：go-toml 会静默忽略未知键，配置写错（比如把
	// metadata.name 当成顶层键）就不会有任何反馈，这里补一条警告。
	var raw map[string]any
	var out []errs.Warning
	if err := toml.Unmarshal(data, &raw); err == nil {
		for k := range raw {
			if !knownKeys[k] {
				out = append(out, errs.Warning{Path: k, Message: "unknown top-level key in pipeline"})
			}
		}
	}
	return &f, out, nil
}
