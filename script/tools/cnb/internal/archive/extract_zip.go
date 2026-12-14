package archive

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// ExtractZip 解压 zip。
func ExtractZip(archive, dest string, opts Options) ([]string, error) {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()

	b := newBudget(opts)
	var files []string
	for _, f := range zr.File {
		name, ok := unpackName(f.Name, opts.Strip)
		if !ok || !selected(name, opts.Include) {
			continue
		}
		target, err := safeJoin(dest, name)
		if err != nil {
			return files, err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, dirMode); err != nil {
				return files, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), dirMode); err != nil {
			return files, err
		}
		if err := unzipOne(f, target, b); err != nil {
			return files, err
		}
		files = append(files, name)
	}
	return files, nil
}

// unzipOne 写出单个 zip 条目。
//
// 保留可执行位：zip 的 external attrs 里带 unix 模式，丢了它，解出来的
// 二进制就不可执行（tar 路径的 writeRegular 同样处理）。
func unzipOne(f *zip.File, target string, b *budget) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, b.reader(rc)); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	mode := fsutil.FileMode
	if f.Mode()&0o111 != 0 {
		mode = 0o755
	}
	return os.Chmod(target, os.FileMode(mode))
}
