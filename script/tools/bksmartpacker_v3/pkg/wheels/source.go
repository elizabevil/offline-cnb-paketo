package wheels

import (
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

// DirSource 从本地目录收集 .whl / .tar.gz / .zip。
type DirSource struct {
	Path string
}

// Files 返回按相对路径排序的分发文件。
func (d DirSource) Files() ([]File, error) {
	var out []File
	err := filepath.Walk(d.Path, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !DistFile(info.Name()) {
			return nil
		}
		rel, err := filepath.Rel(d.Path, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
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
	sortFiles(out)
	return out, nil
}

// DistFile 判断文件名是否是可安装的分发文件。
func DistFile(name string) bool {
	return strings.HasSuffix(name, wheelExt) ||
		strings.HasSuffix(name, ".tar.gz") ||
		strings.HasSuffix(name, ".zip")
}

func sortFiles(files []File) {
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
}
