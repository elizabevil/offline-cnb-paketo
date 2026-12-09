package manifest

import (
	"path/filepath"
	"testing"
)

// TestBundleDir 物料落点解析：以清单目录为锚点，缺省用 bundle 目录名。
func TestBundleDir(t *testing.T) {
	f := &Manifest{Schema: 1}
	if got := f.BundleDir("/repo/project"); got != filepath.Join("/repo/project", DefaultBundle) {
		t.Fatalf("缺省 bundle 目录不对：%s", got)
	}

	f.Bundle.Path = "../bundle"
	if got := f.BundleDir("/repo/project"); got != filepath.Join("/repo/project", "../bundle") {
		t.Fatalf("相对路径解析不对：%s", got)
	}

	f.Bundle.Path = "/opt/bundle"
	if got := f.BundleDir("/repo/project"); got != "/opt/bundle" {
		t.Fatalf("绝对路径应原样返回：%s", got)
	}
}
