package archive

import (
	"archive/tar"
	"os"
)

// ExtractTar 解压未压缩 tar；strip / include / 字节上限与 tar.gz 一致。
func ExtractTar(src, dest string, opts Options) ([]string, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return extractTarReader(tar.NewReader(f), dest, opts)
}
