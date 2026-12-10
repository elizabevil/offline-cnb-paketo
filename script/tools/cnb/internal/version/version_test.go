package version

import (
	"os"
	"path/filepath"
	"testing"
)

// 旁文件是构建时写下的 git 信息：二进制保持可复现，版本输出从旁文件补齐。
func TestGetReadsSidecar(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	side := filepath.Join(filepath.Dir(exe), filepath.Base(exe)+SidecarSuffix)
	if err := os.WriteFile(side, []byte(`{"commit":"abc123","commit_time":"2026-12-10T00:00:00Z","modified":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(side) })

	info := Get()
	if info.Commit != "abc123" {
		t.Errorf("Commit = %q, want abc123", info.Commit)
	}
	if info.CommitTime != "2026-12-10T00:00:00Z" {
		t.Errorf("CommitTime = %q", info.CommitTime)
	}
	if !info.Modified {
		t.Error("Modified 应为 true")
	}
}
