package manifest

import "testing"

// TestUnpackStrategy 归一后的解包方式：别名（tar.gz）应与主名一致，
// 未知 kind 不应给出任何策略。
func TestUnpackStrategy(t *testing.T) {
	cases := map[Kind]Strategy{
		KindBin:   StrategyFile,
		KindDeb:   StrategyPackage,
		KindRPM:   StrategyPackage,
		KindAPK:   StrategyPackage,
		KindTGZ:   StrategyTarGz,
		KindTarGz: StrategyTarGz,
		KindZip:   StrategyZip,
		"rar":     "",
	}
	for kind, want := range cases {
		u := Unpack{Kind: kind}
		if got := u.Strategy(); got != want {
			t.Fatalf("kind=%s: got %q want %q", kind, got, want)
		}
	}
}

// TestArchiveFileName 归档文件名的三级回退：声明 file → 地址文件名 → 合成名。
func TestArchiveFileName(t *testing.T) {
	a := Asset{
		ID: "uv", Version: "0.13.12",
		Unpack:   Unpack{Kind: "tgz"},
		Platform: map[string]Source{"linux-amd64": {URL: "https://example.com/uv-x86_64.tar.gz"}},
	}
	if got := a.ArchiveFileName("linux-amd64"); got != "uv-x86_64.tar.gz" {
		t.Fatalf("按地址取名不对：%s", got)
	}

	a.Platform["linux-amd64"] = Source{ArchiveFile: "declared.tgz"}
	if got := a.ArchiveFileName("linux-amd64"); got != "declared.tgz" {
		t.Fatalf("声明的 file 应优先：%s", got)
	}

	a.Platform["linux-amd64"] = Source{}
	if got := a.ArchiveFileName("linux-amd64"); got != "uv-0.13.12-amd64.tgz" {
		t.Fatalf("合成名不对：%s", got)
	}
}
