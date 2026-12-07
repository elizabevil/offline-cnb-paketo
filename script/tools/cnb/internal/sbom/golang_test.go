package sbom

import (
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestCollectGo(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "goapp")
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w", "-o", bin, "./testdata/goapp")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v\n%s", err, out)
	}
	doc, err := CollectGo(bin)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, c := range doc.Components {
		if strings.HasPrefix(c.PURL, "pkg:golang/github.com/spf13/cobra@") {
			found = true
			if c.Name != "github.com/spf13/cobra" || c.Version == "" {
				t.Errorf("component = %+v", c)
			}
		}
	}
	if !found {
		t.Fatalf("cobra dependency missing: %+v", doc.Components)
	}
}

func TestGoComponents(t *testing.T) {
	deps := []*debug.Module{
		nil,
		{Path: "example.com/direct", Version: "v1.2.3"},
		{Path: "example.com/original", Version: "v1.0.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v1.0.1"}},
		{Path: "example.com/local", Version: "v1.0.0", Replace: &debug.Module{Path: "../local"}},
		{Path: "example.com/direct", Version: "v1.2.3"},
	}
	doc := NewDocument(goComponents(deps)...)
	if len(doc.Components) != 3 {
		t.Fatalf("components = %d, want 3: %+v", len(doc.Components), doc.Components)
	}
	byPURL := make(map[string]Component, len(doc.Components))
	for _, c := range doc.Components {
		byPURL[c.PURL] = c
	}
	if _, ok := byPURL["pkg:golang/example.com/direct@v1.2.3"]; !ok {
		t.Errorf("missing direct module: %+v", byPURL)
	}
	if _, ok := byPURL["pkg:golang/example.com/fork@v1.0.1"]; !ok {
		t.Errorf("missing replaced module: %+v", byPURL)
	}
	if _, ok := byPURL["pkg:golang/example.com/local@v1.0.0"]; !ok {
		t.Errorf("missing local-replaced module: %+v", byPURL)
	}
}

func TestCollectGoMissingBinary(t *testing.T) {
	if _, err := CollectGo(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing binary")
	}
}
