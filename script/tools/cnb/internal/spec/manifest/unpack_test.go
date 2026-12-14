package manifest

import (
	"strings"
	"testing"
)

// unpack.dir 必填：空目录名会把物料铺到 binaries 根，必须在校验阶段拒绝。
func TestUnpackDirIsRequired(t *testing.T) {
	m := &Manifest{Assets: []Asset{{
		ID:      "demo",
		Version: "1.0",
		Unpack:  Unpack{Kind: KindTGZ, Expect: []string{"bin"}},
		Platform: map[string]Source{
			"linux-amd64": {URL: "https://example.com/x.tgz"},
		},
	}}}
	errs := m.Validate()
	if len(errs) == 0 {
		t.Fatal("空 unpack.dir 应报错")
	}
	found := false
	for _, e := range errs {
		if strings.Contains(e.Error(), "unpack.dir is required") {
			found = true
		}
	}
	if !found {
		t.Errorf("错误信息应指出 unpack.dir: %v", errs)
	}
}

// Dir() 不做默认补全：没声明就是空串。
func TestDirDoesNotDefaultToDot(t *testing.T) {
	a := Asset{Unpack: Unpack{Dir: ""}}
	if got := a.Dir(); got != "" {
		t.Errorf("Dir() = %q, want 空（不补 \"）", got)
	}
}

// 未知 kind 的扩展名是空，不猜 .tar。
func TestExtensionUnknownIsEmpty(t *testing.T) {
	cases := map[Kind]string{
		KindTGZ:    ".tgz",
		KindTarGz:  ".tgz",
		KindTar:    ".tar",
		KindZip:    ".zip",
		KindDeb:    ".deb",
		KindRPM:    ".rpm",
		KindAPK:    ".apk",
		KindBin:    "",
		Kind("xz"): "",
	}
	for kind, want := range cases {
		if got := kind.Extension(); got != want {
			t.Errorf("%q.Extension() = %q, want %q", kind, got, want)
		}
	}
}

// 未压缩 tar 是独立策略，有自己的解包方式。
func TestStrategyForPlainTar(t *testing.T) {
	if got := (Unpack{Kind: KindTar}).Strategy(); got != StrategyTar {
		t.Errorf("Strategy() = %q, want %q", got, StrategyTar)
	}
}
