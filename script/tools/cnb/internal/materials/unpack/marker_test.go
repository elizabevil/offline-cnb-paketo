package unpack

import (
	"os"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// JSON 同步标记与 legacy 标记必须是两个文件。
//
// legacy 标记（<ref>.sha256）存的是纯 sha256，verify 拿它与 lock 里的哈希
// 比对；两者写到一个文件，legacy 就被 JSON 覆盖 → 每个物料都报"未解包"。
func TestMarkerAndSyncMarkerAreDifferentFiles(t *testing.T) {
	dir := t.TempDir()
	ref := manifest.AssetRef{ID: "demo", Version: "1.0"}
	sha := "abc123"

	if err := WriteLegacyMarker(dir, "linux-amd64", ref.String(), sha); err != nil {
		t.Fatal(err)
	}
	if err := WriteMarker(dir, "linux-amd64", Marker{
		ID: "demo", Version: "1.0", Platform: "linux-amd64", SHA256: sha,
	}); err != nil {
		t.Fatal(err)
	}

	legacy := protocol.MarkerPath(dir, "linux-amd64", ref.String())
	sync := protocol.SyncPath(dir, "linux-amd64", ref.String())
	if legacy == sync {
		t.Fatalf("legacy 与 sync 标记路径相同: %s", legacy)
	}
	data, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != sha {
		t.Errorf("legacy 标记 = %q, want %q（不能被 JSON 覆盖）", data, sha)
	}
}
