package sbom

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildLayer(t *testing.T) {
	doc := BuildLayer(LayerOptions{
		Name:      "go",
		Version:   "1.27.4",
		Arch:      "amd64",
		PURL:      "pkg:generic/go",
		License:   "BSD-3-Clause",
		LayerType: "build",
	})
	if len(doc.Components) != 1 {
		t.Fatalf("components = %d, want 1", len(doc.Components))
	}
	c := doc.Components[0]
	if c.BOMRef != "pkg:generic/go@1.27.4?arch=amd64" {
		t.Errorf("bom-ref = %q", c.BOMRef)
	}
	if c.PURL != c.BOMRef {
		t.Errorf("purl = %q, want %q", c.PURL, c.BOMRef)
	}
	if len(c.Licenses) != 1 || c.Licenses[0].License.ID != "BSD-3-Clause" {
		t.Errorf("licenses = %+v", c.Licenses)
	}
	if len(c.Properties) != 1 || c.Properties[0].Name != propertyLayerType || c.Properties[0].Value != "build" {
		t.Errorf("properties = %+v", c.Properties)
	}
}

func TestLayerOptionsValidate(t *testing.T) {
	cases := []struct {
		name string
		opts LayerOptions
		ok   bool
	}{
		{name: "valid", opts: LayerOptions{Name: "go", Version: "1.27.4"}, ok: true},
		{name: "missing name", opts: LayerOptions{Version: "1.27.4"}},
		{name: "missing version", opts: LayerOptions{Name: "go"}},
	}
	for _, tc := range cases {
		err := tc.opts.Validate()
		if tc.ok && err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}
}

func TestFinalizeDedupesAndSorts(t *testing.T) {
	doc := NewDocument(
		Component{Type: TypeLibrary, Name: "b", Version: "2", PURL: "pkg:pypi/b@2"},
		Component{Type: TypeLibrary, Name: "a", Version: "1", PURL: "pkg:pypi/a@1"},
		Component{Type: TypeLibrary, Name: "b", Version: "2", PURL: "pkg:pypi/b@2"},
	)
	if len(doc.Components) != 2 {
		t.Fatalf("components = %d, want 2", len(doc.Components))
	}
	if doc.Components[0].BOMRef != "pkg:pypi/a@1" || doc.Components[1].BOMRef != "pkg:pypi/b@2" {
		t.Errorf("order = %q, %q", doc.Components[0].BOMRef, doc.Components[1].BOMRef)
	}
}

func TestWriteEmptyComponents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.sbom.cdx.json")
	if err := Write(path, Document{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.BOMFormat != FormatCycloneDX || doc.SpecVersion != SpecVersion {
		t.Errorf("doc = %+v", doc)
	}
	if doc.Components == nil || len(doc.Components) != 0 {
		t.Errorf("components = %#v, want empty slice", doc.Components)
	}
}

// TestWriteSerializesComponents 锁定 JSON 输出结构，防止 encoding/json 底层实现变更破坏合同。
func TestWriteSerializesComponents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layer.sbom.cdx.json")
	doc := NewDocument(Component{
		Type:       TypeLibrary,
		BOMRef:     "pkg:pypi/requests@2.31.0",
		Name:       "requests",
		Version:    "2.31.0",
		PURL:       "pkg:pypi/requests@2.31.0",
		Licenses:   []License{{License: LicenseID{ID: "Apache-2.0"}}},
		Properties: []Property{{Name: propertyLayerType, Value: "build"}},
	})
	if err := Write(path, doc); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		BOMFormat   string           `json:"bomFormat"`
		SpecVersion string           `json:"specVersion"`
		Components  []map[string]any `json:"components"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw.BOMFormat != FormatCycloneDX || raw.SpecVersion != SpecVersion {
		t.Fatalf("document = %+v", raw)
	}
	if len(raw.Components) != 1 {
		t.Fatalf("components = %d, want 1", len(raw.Components))
	}
	c := raw.Components[0]
	if c["type"] != TypeLibrary || c["name"] != "requests" || c["version"] != "2.31.0" {
		t.Errorf("component = %+v", c)
	}
	if c["bom-ref"] != "pkg:pypi/requests@2.31.0" || c["purl"] != "pkg:pypi/requests@2.31.0" {
		t.Errorf("bom-ref/purl = %v/%v", c["bom-ref"], c["purl"])
	}
	licenses, ok := c["licenses"].([]any)
	if !ok || len(licenses) != 1 {
		t.Fatalf("licenses = %#v", c["licenses"])
	}
	license, ok := licenses[0].(map[string]any)["license"].(map[string]any)
	if !ok {
		t.Fatalf("license = %#v", licenses[0])
	}
	if license["id"] != "Apache-2.0" {
		t.Errorf("license id = %v", license["id"])
	}
	if _, hasName := license["name"]; hasName {
		t.Errorf("license name should be omitted when id is set: %#v", license)
	}
	props, ok := c["properties"].([]any)
	if !ok || len(props) != 1 {
		t.Fatalf("properties = %#v", c["properties"])
	}
	prop, ok := props[0].(map[string]any)
	if !ok || prop["name"] != propertyLayerType || prop["value"] != "build" {
		t.Errorf("property = %#v", props[0])
	}
}
