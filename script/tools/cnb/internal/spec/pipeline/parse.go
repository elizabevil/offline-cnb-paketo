package pipeline

import (
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// knownKeys 是 File 支持的顶层键，从 struct tag 推导。
//
// 手写清单会与字段漂移——这里曾经把「字段路径」常量（metadata.name、
// project.variants）当成顶层键写进来，导致合法配置被警告。tag 是唯一来源。
var knownKeys = func() map[string]bool {
	out := map[string]bool{}
	t := reflect.TypeFor[File]()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("toml"), ",")
		if name == "" || name == "-" {
			continue
		}
		out[name] = true
	}
	return out
}()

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
