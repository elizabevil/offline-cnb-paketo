package archive

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/strutil"
)

// location 是一个归档条目的落盘位置。
type location struct {
	// Name 是相对解包目录的路径（去掉了 strip 层）。
	Name string
	// Path 是落盘路径（已防路径逃逸）。
	Path string
}

// locate 解析归档条目：去 strip 层、按 include 过滤、挡路径逃逸。
//
// 返回 ok=false 表示跳过该条目：层数不够 strip（目录条目本身）、或未命中 include。
func locate(dest, entry string, opts Options) (location, bool, error) {
	name := strings.TrimPrefix(path.Clean(entry), "/")
	for range opts.Strip {
		_, rest, found := strings.Cut(name, "/")
		if !found {
			return location{}, false, nil
		}
		name = rest
	}
	if name == "." || name == "" {
		return location{}, false, nil
	}
	if len(opts.Include) > 0 && !slices.ContainsFunc(opts.Include, func(pat string) bool {
		return strutil.Match(pat, name)
	}) {
		return location{}, false, nil
	}
	target := filepath.Join(dest, filepath.FromSlash(name))
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return location{}, false, fmt.Errorf("unsafe path %q", entry)
	}
	return location{Name: name, Path: target}, true, nil
}
