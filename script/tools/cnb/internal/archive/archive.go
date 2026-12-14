// Package archive 提供带路径安全校验的 tar.gz / zip 解包。
package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"os"
	"path/filepath"
)

// 解包时的权限（与 fsutil 保持一致）。
const (
	dirMode  = fsutil.DirMode
	fileMode = fsutil.FileMode
)

// ExtractTarGz 解压 tar.gz。
func ExtractTarGz(archive, dest string, opts Options) ([]string, error) {
	f, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()

	return extractTarReader(tar.NewReader(gz), dest, opts)
}

// extractTarReader 从 tar.Reader 解包。
func extractTarReader(tr *tar.Reader, dest string, opts Options) ([]string, error) {
	b := newBudget(opts)
	var files []string
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return files, err
		}
		loc, ok, err := locate(dest, h.Name, opts)
		if err != nil {
			return files, err
		}
		if !ok {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(loc.Path, dirMode); err != nil {
				return files, err
			}
		case tar.TypeReg:
			if err := writeRegular(tr, loc.Path, h.Mode, b); err != nil {
				return files, err
			}
			files = append(files, loc.Name)
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(loc.Path), dirMode); err != nil {
				return files, err
			}
			_ = os.Remove(loc.Path)
			if err := os.Symlink(h.Linkname, loc.Path); err != nil {
				return files, err
			}
		}
	}
}
