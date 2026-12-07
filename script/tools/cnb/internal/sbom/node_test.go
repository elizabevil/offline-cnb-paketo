package sbom

import (
	"path/filepath"
	"testing"
)

func TestCollectNode(t *testing.T) {
	doc, err := CollectNode(filepath.Join("testdata", "node"))
	if err != nil {
		t.Fatal(err)
	}
	// nested/left-pad 与顶层重复、noversion/broken 被跳过。
	if len(doc.Components) != 3 {
		t.Fatalf("components = %d, want 3: %+v", len(doc.Components), doc.Components)
	}
	byPURL := make(map[string]Component, len(doc.Components))
	for _, c := range doc.Components {
		byPURL[c.PURL] = c
	}
	scoped, ok := byPURL["pkg:npm/%40scope/widget@2.0.0"]
	if !ok {
		t.Fatalf("missing scoped package: %+v", byPURL)
	}
	if got := scoped.Licenses[0].License.ID; got != "Apache-2.0" {
		t.Errorf("scoped license = %q, want Apache-2.0", got)
	}
	legacy := byPURL["pkg:npm/legacy@0.1.0"]
	if got := legacy.Licenses[0].License.ID; got != "BSD-3-Clause" {
		t.Errorf("legacy license = %q, want BSD-3-Clause", got)
	}
}

func TestCollectNodeMissingDir(t *testing.T) {
	if _, err := CollectNode(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing modules dir")
	}
}
