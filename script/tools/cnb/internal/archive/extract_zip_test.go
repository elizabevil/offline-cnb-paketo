package archive

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// zip 里的可执行位必须保留：解出来的二进制不可执行，调用方只能得到
// "Permission denied"，而且往往被 || true 吞掉。
func TestExtractZipPreservesExecBit(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "tool.zip")
	out, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for name, mode := range map[string]os.FileMode{
		"tool":        0o755,
		"tool.config": 0o644,
	} {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "out")
	if _, err := ExtractZip(zipPath, dest, Options{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dest, "tool"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("可执行位丢失：mode=%v", info.Mode())
	}
	cfg, err := os.Stat(filepath.Join(dest, "tool.config"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode()&0o111 != 0 {
		t.Errorf("普通文件不该有可执行位：mode=%v", cfg.Mode())
	}
}
