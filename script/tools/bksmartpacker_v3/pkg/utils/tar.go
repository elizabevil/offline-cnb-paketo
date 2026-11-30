package utils

import (
	"archive/tar"
	"io"
	"os"
)

// CopyFileToTar 把普通文件内容写入当前 tar 条目。
// tar header 由调用方写入。
func CopyFileToTar(tw *tar.Writer, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(tw, f); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
