package manifest

import (
	"bytes"
	"testing"
)

func testAsset(id, ver string, def bool) Asset {
	return Asset{
		ID: id, Version: ver, Default: def,
		Unpack:   Unpack{Kind: "tgz", Dir: id + "/" + ver, Expect: []string{"x"}},
		Platform: map[string]Source{"linux-amd64": {URL: "https://example.com/x.tgz"}},
	}
}

func TestValidate(t *testing.T) {
	ok := &Manifest{
		Schema: 1,
		Meta:   Meta{Platforms: []string{"linux-amd64"}},
		Assets: []Asset{testAsset("lifecycle", "0.21.13", true)},
	}
	if problems := ok.Validate(); len(problems) != 0 {
		t.Fatalf("valid manifest rejected: %v", problems)
	}

	bad := &Manifest{
		Schema: 2,
		Meta:   Meta{Platforms: []string{"linux-amd64"}},
		Assets: []Asset{
			{ID: "dup", Version: "", Unpack: Unpack{Kind: "rar"}},
			{ID: "dup", Version: "1", Unpack: Unpack{Kind: "tgz", Expect: []string{"x"}},
				Platform: map[string]Source{"linux-arm64": {URL: "not-a-url"}}},
		},
	}
	if problems := bad.Validate(); len(problems) == 0 {
		t.Fatal("非法 manifest 未被识别")
	}
}

func TestListColumns(t *testing.T) {
	f := &Manifest{Assets: []Asset{testAsset("fnm", "1.39.0", true)}}
	var buf bytes.Buffer
	f.WriteList(&buf)
	want := "fnm\t1.39.0\ttgz\tlinux-amd64\n"
	if buf.String() != want {
		t.Fatalf("list 输出不符合契约\n got: %q\nwant: %q", buf.String(), want)
	}
}

func TestFindByRefAndDefault(t *testing.T) {
	f := &Manifest{Assets: []Asset{
		testAsset("lifecycle", "0.21.13", true),
		testAsset("lifecycle", "0.17.6", false),
	}}
	if a, err := f.Find("lifecycle"); err != nil || a.Version != "0.21.13" {
		t.Fatalf("默认版本选中错误: %v", err)
	}
	if a, err := f.Find("lifecycle@0.17.6"); err != nil || a.Version != "0.17.6" {
		t.Fatalf("显式版本选中错误: %v", err)
	}
}

func TestDirExpandsVersion(t *testing.T) {
	a := testAsset("lifecycle", "0.21.13", true)
	if got := a.Dir(); got != "lifecycle/0.21.13" {
		t.Fatalf("dir 展开错误: %s", got)
	}
	if got := a.ExpectedPaths(PlatformAMD64); len(got) != 1 || got[0] != "lifecycle/0.21.13/x" {
		t.Fatalf("expect 展开错误: %v", got)
	}
}

// Find 的 ref 解析走 ParseRef：畸形引用报错，而不是当成"找不到"。
func TestFindRejectsMalformedRef(t *testing.T) {
	f := &Manifest{Assets: []Asset{{ID: "uv", Version: "0.13.12"}}}
	for _, ref := range []Ref{"", "uv@", "@0.13.12"} {
		if _, err := f.Find(ref); err == nil {
			t.Errorf("Find(%q) 应报错", ref)
		}
	}
}
