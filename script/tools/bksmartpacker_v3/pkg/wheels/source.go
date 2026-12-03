package wheels

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// File 是待落盘的一个分发文件；Open 由来源实现。
type File struct {
	Name string
	Size int64
	Open func() (io.ReadCloser, error)
}

// Source 提供待落盘的分发文件集合。新增来源（tar 包、物料、镜像层）
// 只需实现本接口，哈希与落盘逻辑不必复制。
type Source interface {
	Files() ([]File, error)
}

// DirSource 从本地目录收集 .whl / .tar.gz / .zip，按文件名去重。
// 文件名即内容标识，因此哈希不随源目录布局变化。
type DirSource struct {
	Path string
}

// Files 返回按文件名排序的分发文件。
func (d DirSource) Files() ([]File, error) {
	seen := map[string]string{}
	var out []File
	err := filepath.Walk(d.Path, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !DistFile(info.Name()) {
			return nil
		}
		name := info.Name()
		if prev, ok := seen[name]; ok {
			return fmt.Errorf("duplicate distribution file %q: %s 与 %s", name, prev, p)
		}
		seen[name] = p
		out = append(out, File{
			Name: name,
			Size: info.Size(),
			Open: func() (io.ReadCloser, error) { return os.Open(p) },
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// DistFile 判断文件名是否是可安装的分发文件。
func DistFile(name string) bool {
	return strings.HasSuffix(name, wheelExt) ||
		strings.HasSuffix(name, ".tar.gz") ||
		strings.HasSuffix(name, ".zip")
}
