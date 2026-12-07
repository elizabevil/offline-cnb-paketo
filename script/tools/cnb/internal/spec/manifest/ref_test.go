package manifest

import "testing"

// TestRefRuleIsSingle 固定引用拼接规则：清单、lock、解析三处必须同形。
// 规则与 npm 的 "name@version" 一致：id@version。
func TestRefRuleIsSingle(t *testing.T) {
	const want = "uv@0.13.12"

	if got := string(RefOf("uv", "0.13.12")); got != want {
		t.Fatalf("RefOf: got %q want %q", got, want)
	}
	asset := Asset{ID: "uv", Version: "0.13.12"}
	if got := string(asset.Ref()); got != want {
		t.Fatalf("Asset.Ref: got %q want %q", got, want)
	}
	locked := LockedAsset{ID: "uv", Version: "0.13.12"}
	if got := string(locked.Ref()); got != want {
		t.Fatalf("LockedAsset.Ref: got %q want %q", got, want)
	}
}
