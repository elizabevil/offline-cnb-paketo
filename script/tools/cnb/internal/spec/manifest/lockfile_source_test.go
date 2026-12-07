package manifest

import "testing"

// TestLockFileSourceHas 锁定来源的读取与判定：
// 未锁定返回零值；已锁定返回该平台的条目。
func TestLockFileSourceHas(t *testing.T) {
	l := &LockFile{Schema: 1}
	a := &Asset{ID: "uv", Version: "0.13.12"}

	if got := l.Source(a, "linux-amd64"); got.SHA256 != "" {
		t.Fatalf("未锁定时应返回零值：%+v", got)
	}
	if l.Has(a, "linux-amd64") {
		t.Fatal("未锁定时 Has 应为 false")
	}

	l.Set(a, "linux-amd64", LockedSource{URL: "u", Size: 7, SHA256: "abc"})
	got := l.Source(a, "linux-amd64")
	if got.SHA256 != "abc" || got.Size != 7 || got.URL != "u" {
		t.Fatalf("Source 返回错误条目：%+v", got)
	}
	if !l.Has(a, "linux-amd64") {
		t.Fatal("已锁定时 Has 应为 true")
	}
	if l.Has(a, "linux-arm64") {
		t.Fatal("其它平台不应被视为已锁定")
	}
}

// TestLockFilePrune 清单中已不存在的条目必须被剪除。
func TestLockFilePrune(t *testing.T) {
	l := &LockFile{Schema: 1}
	l.Set(&Asset{ID: "keep", Version: "1.0"}, "linux-amd64", LockedSource{SHA256: "x"})
	l.Set(&Asset{ID: "gone", Version: "0.1"}, "linux-amd64", LockedSource{SHA256: "y"})

	m := &File{Schema: 1, Assets: []Asset{{ID: "keep", Version: "1.0"}}}
	l.Prune(m)

	if len(l.Locked) != 1 || l.Locked[0].ID != "keep" {
		t.Fatalf("Prune 结果不对：%+v", l.Locked)
	}
}
