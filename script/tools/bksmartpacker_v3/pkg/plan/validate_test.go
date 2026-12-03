package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildPlanValidate(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	p := BuildPlan{
		Src:              src,
		Dest:             filepath.Join(root, "s-mart.tar.gz"),
		AppCode:          "app",
		PackagingVersion: PackagingVersionV1,
		Steps: []*ModuleBuildStep{{
			AppCode: "app", ModuleName: "web", Src: src,
		}},
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestBuildPlanValidateRejectsMissingSource(t *testing.T) {
	p := BuildPlan{
		Src:              filepath.Join(t.TempDir(), "missing"),
		Dest:             filepath.Join(t.TempDir(), "s-mart.tar.gz"),
		AppCode:          "app",
		PackagingVersion: PackagingVersionV2,
		Groups: []*ModuleBuildGroup{{
			AppCode: "app", ModuleName: "web", Src: filepath.Join(t.TempDir(), "missing"),
		}},
	}
	if err := p.Validate(); err == nil {
		t.Fatal("expected error")
	}
}
