package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExistsOrErr(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if ok, err := ExistsOrErr(file); err != nil || !ok {
		t.Fatalf("存在: ok=%v err=%v", ok, err)
	}
	if ok, err := ExistsOrErr(filepath.Join(dir, "missing")); err != nil || ok {
		t.Fatalf("不存在应返回 false, nil: ok=%v err=%v", ok, err)
	}
	if ok, _ := ExistsOrErr(dir); !ok {
		t.Error("目录也算存在")
	}
}

// 缺权限时不能谎报"不存在"：要把错误交出去。
func TestExistsOrErrReportsPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 无视权限位")
	}
	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	ok, err := ExistsOrErr(filepath.Join(locked, "child"))
	if err == nil {
		t.Fatalf("应报权限错误: ok=%v", ok)
	}
	if ok {
		t.Error("权限错误时不该说存在")
	}
}

func TestRemoveIfExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveIfExists(file); err != nil {
		t.Fatalf("删除已存在文件: %v", err)
	}
	if err := RemoveIfExists(file); err != nil {
		t.Fatalf("删除不存在的文件应成功: %v", err)
	}
}

func TestSize(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Size(file); got != 5 {
		t.Errorf("Size = %d, want 5", got)
	}
	if got := Size(filepath.Join(dir, "missing")); got != 0 {
		t.Errorf("不存在应返回 0, got %d", got)
	}
}
