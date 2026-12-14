package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 解压炸弹防护：压缩包里极小的输入可以膨胀到写满磁盘，超过上限必须报错。
func TestExtractZipRejectsOutputOverLimit(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bomb.zip")
	writeZip(t, zipPath, "payload", 4<<20) // 4 MiB 内容，压缩后极小

	dest := filepath.Join(dir, "out")
	_, err := ExtractZip(zipPath, dest, Options{MaxBytes: 1 << 20})
	if err == nil {
		t.Fatal("超过解压上限应报错")
	}
	if !strings.Contains(err.Error(), "decompression bomb") {
		t.Errorf("错误信息应说明原因: %v", err)
	}
}

func TestExtractTarGzRejectsOutputOverLimit(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "bomb.tar.gz")
	writeTarGz(t, tarPath, "payload", 4<<20)

	dest := filepath.Join(dir, "out")
	_, err := ExtractTarGz(tarPath, dest, Options{MaxBytes: 1 << 20})
	if err == nil {
		t.Fatal("超过解压上限应报错")
	}
}

// 恰好等于上限时放行：不能因为预算用完就把正常归档判成炸弹。
func TestExtractAllowsExactLimit(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "exact.tar.gz")
	writeTarGz(t, tarPath, "payload", 1<<20)

	dest := filepath.Join(dir, "out")
	if _, err := ExtractTarGz(tarPath, dest, Options{MaxBytes: 1 << 20}); err != nil {
		t.Fatalf("恰好等于上限应放行: %v", err)
	}
}

// 默认上限是 1 GiB；Options.MaxBytes 为 0 时用它。
func TestDefaultMaxBytesIsOneGiB(t *testing.T) {
	if got := newBudget(Options{}).max; got != DefaultMaxBytes {
		t.Errorf("默认上限 = %d, want %d", got, DefaultMaxBytes)
	}
	if DefaultMaxBytes != 1<<30 {
		t.Errorf("默认上限应是 1 GiB, got %d", DefaultMaxBytes)
	}
}

func writeZip(t *testing.T, path, name string, size int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(bytes.Repeat([]byte("a"), size)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeTarGz(t *testing.T, path, name string, size int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := bytes.Repeat([]byte("a"), size)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
