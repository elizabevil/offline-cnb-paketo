package manifest

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// Load 读取并解析物料清单文件。
func Load(path string) (*Manifest, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, &errs.NotFound{Kind: "lock file", Ref: path}
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, readErr
	}
	f, _, parseErr := Parse(data)
	if parseErr != nil {
		return nil, errs.Wrap("parse toml", parseErr)
	}
	return f, nil
}

// WriteList 以 TSV 输出清单（id、version、kind、平台）。
func WriteList(w io.Writer, f *Manifest) {
	for _, a := range f.Assets {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", a.ID, a.Version, a.Unpack.Kind, strings.Join(slices.Sorted(maps.Keys(a.Platform)), ","))
	}
}
