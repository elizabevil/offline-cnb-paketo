package appdesc

import (
	"os"
	"path/filepath"
	"testing"

	"bksmartpacker/pkg/model"
)

func TestLoadReadsYAML(t *testing.T) {
	dir := t.TempDir()
	data := []byte("specVersion: 1\nappVersion: \"1.0\"\napp:\n  bkAppCode: demo\nmodules:\n  - name: default\n")
	if err := os.WriteFile(filepath.Join(dir, "app_desc.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	app, raw, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if app.AppInfo.Code != "demo" || len(app.Modules) != 1 || app.Modules[0].Name != "default" {
		t.Fatalf("unexpected app_desc: %+v", app)
	}
	if string(raw) != string(data) {
		t.Fatalf("raw = %q", raw)
	}
}

func TestLoadRenamesYML(t *testing.T) {
	dir := t.TempDir()
	data := []byte("specVersion: 1\napp:\n  bkAppCode: demo\n")
	if err := os.WriteFile(filepath.Join(dir, "app_desc.yml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "app_desc.yaml")); err != nil {
		t.Fatalf("expected app_desc.yaml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "app_desc.yml")); !os.IsNotExist(err) {
		t.Fatalf("expected app_desc.yml removed, got %v", err)
	}
}

func TestFilter(t *testing.T) {
	app := model.ApplicationDescription{Modules: []model.ModuleDescription{{Name: "a"}, {Name: "b"}}}
	if err := Filter(&app, nil, false); err != nil {
		t.Fatal(err)
	}
	if len(app.Modules) != 2 {
		t.Fatalf("no module filter should keep all: %+v", app.Modules)
	}
	if err := Filter(&app, []string{"a"}, false); err == nil {
		t.Fatal("expected partial package rejection")
	}
	if err := Filter(&app, []string{"a"}, true); err != nil {
		t.Fatal(err)
	}
	if len(app.Modules) != 1 || app.Modules[0].Name != "a" {
		t.Fatalf("filtered = %+v", app.Modules)
	}
	if err := Filter(&app, []string{"missing"}, true); err == nil {
		t.Fatal("expected unknown module error")
	}
}

func TestDetectLogoFile(t *testing.T) {
	dir := t.TempDir()
	if got := DetectLogoFile(dir); got != "" {
		t.Fatalf("DetectLogoFile = %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "logo.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DetectLogoFile(dir); got != "logo.jpg" {
		t.Fatalf("DetectLogoFile = %q", got)
	}
}
