package sbom

import (
	"path/filepath"
	"testing"
)

func TestCollectPython(t *testing.T) {
	doc, err := CollectPython(filepath.Join("testdata", "python"))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Components) != 3 {
		t.Fatalf("components = %d, want 3", len(doc.Components))
	}
	byPURL := make(map[string]Component, len(doc.Components))
	for _, c := range doc.Components {
		byPURL[c.PURL] = c
	}
	requests, ok := byPURL["pkg:pypi/requests@2.31.0"]
	if !ok {
		t.Fatalf("missing requests: %+v", byPURL)
	}
	if got := requests.Licenses[0].License.ID; got != "Apache-2.0" {
		t.Errorf("requests license = %q, want Apache-2.0", got)
	}
	urllib3 := byPURL["pkg:pypi/urllib3@2.2.1"]
	if got := urllib3.Licenses[0].License.ID; got != "MIT" {
		t.Errorf("urllib3 license = %q, want MIT", got)
	}
	pip := byPURL["pkg:pypi/pip@24.0"]
	if got := pip.Licenses[0].License.Name; got != "MIT License" {
		t.Errorf("pip license = %q, want MIT License", got)
	}
}

func TestCollectPythonMissingVenv(t *testing.T) {
	if _, err := CollectPython(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing venv")
	}
}

func TestCollectPythonNoSitePackages(t *testing.T) {
	if _, err := CollectPython(t.TempDir()); err == nil {
		t.Fatal("expected error without site-packages")
	}
}
