package lifecycle

import "testing"

const bpSample = `
api = "0.12"

[buildpack]
  id = "paketo-buildpacks/go-build"
  name = "Go Build"
  version = "2.3.0"

[[metadata.dependencies]]
  name = "go"
  version = "1.27.5"

[[stacks]]
  id = "*"
`

func TestParseBuildpack(t *testing.T) {
	bp, err := ParseBuildpack([]byte(bpSample))
	if err != nil {
		t.Fatal(err)
	}
	if bp.API != "0.12" || bp.BuildpackInfo.ID != "paketo-buildpacks/go-build" || bp.BuildpackInfo.Version != "2.3.0" {
		t.Fatalf("字段解析不符: %+v", bp)
	}
	if len(bp.MetadataSection.Dependencies) != 1 {
		t.Fatalf("依赖解析不符: %+v", bp.MetadataSection)
	}
}
