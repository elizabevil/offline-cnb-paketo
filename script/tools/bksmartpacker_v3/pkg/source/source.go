package source

import (
	"archive/tar"
	"bksmartpacker/pkg/archive"
	"compress/gzip"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/errors"
)

const procfileName = "Procfile"

// Build 把源码目录打成 tar.gz，并写入生成的 Procfile。
// 不修改源目录：Procfile 只写入归档。
func Build(src, procfileContent, destPath string) error {
	out, err := os.Create(destPath)
	if err != nil {
		return errors.Wrap(err, "failed to create source tarball")
	}
	defer func() { _ = out.Close() }()

	gz := gzip.NewWriter(out)
	defer func() { _ = gz.Close() }()
	tw := tar.NewWriter(gz)

	if err := writeProcfileEntry(tw, procfileContent); err != nil {
		return err
	}
	if err := writeSourceEntries(tw, src); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return errors.Wrap(err, "failed to close tar writer")
	}
	if err := gz.Close(); err != nil {
		return errors.Wrap(err, "failed to close gzip writer")
	}
	if err := out.Close(); err != nil {
		return errors.Wrap(err, "failed to close source tarball")
	}
	return nil
}

// writeProcfileEntry 把生成的 Procfile 写入归档。
func writeProcfileEntry(tw *tar.Writer, content string) error {
	body := []byte(content)
	hdr := &tar.Header{
		Name:     procfileName,
		Mode:     0o644,
		Size:     int64(len(body)),
		Typeflag: tar.TypeReg,
		ModTime:  time.Unix(0, 0),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err := tw.Write(body)
	return err
}

// writeSourceEntries 以 src 为根写入归档；归档内路径不带 src 前缀。
func writeSourceEntries(tw *tar.Writer, src string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == src {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		// 根 Procfile 已由 writeProcfileEntry 写入，跳过源目录中的旧文件。
		if rel == procfileName {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		}
		hdr, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if d.IsDir() {
			hdr.Name += "/"
		}
		hdr.Uid, hdr.Gid = 0, 0
		hdr.Uname, hdr.Gname = "", ""
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return archive.CopyFileToTar(tw, path)
	})
}
