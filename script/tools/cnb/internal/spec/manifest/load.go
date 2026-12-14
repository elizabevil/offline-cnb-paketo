package manifest

import (
	"fmt"
	"io"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"maps"
	"os"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// Load 读取并解析物料清单文件。
func Load(path string) (*Manifest, error) {
	ok, statErr := fsutil.ExistsOrErr(path)
	if statErr != nil {
		return nil, statErr
	}
	if !ok {
		return nil, &errs.NotFound{Kind: "lock file", Ref: path}
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, readErr
	}
	f, parseErr := Parse(data)
	if parseErr != nil {
		return nil, errs.Wrap("parse toml", parseErr)
	}
	return f, nil
}

// WriteList 以 TSV 输出清单（id、version、kind、平台）。
func (f *Manifest) WriteList(w io.Writer) {
	for _, a := range f.Assets {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", a.ID, a.Version, a.Unpack.Kind, strings.Join(slices.Sorted(maps.Keys(a.Platform)), ","))
	}
}
