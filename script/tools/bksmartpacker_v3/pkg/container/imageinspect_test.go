package container

import (
	"reflect"
	"testing"

	"bksmartpacker/pkg/model"
)

// `image inspect` 的返回结构样本（按 podman 5 / docker 27 的结构手写，待真机校正）。
// 两者都返回 JSON 数组、字段名首字母大写；差异在多架构清单：
// podman 带 ManifestType 与 Manifests[]，docker 只有 Size=-1、RootFS.Layers=null。
const (
	podmanSingleImage = `[
  {
    "Id": "sha256:1b2c3d",
    "Digest": "sha256:4e5f6a",
    "RepoTags": ["localhost/offline-paketo-bk/builder:arm64-distroless-gnu"],
    "Created": "2026-12-15T23:00:00Z",
    "Architecture": "arm64",
    "Os": "linux",
    "Size": 123456789,
    "GraphDriver": {"Name": "overlay", "Data": {}},
    "RootFS": {"Type": "layers", "Layers": ["sha256:aaa", "sha256:bbb"]},
    "Labels": {"io.buildpacks.base.distro.name": "debian"},
    "Env": ["PATH=/usr/bin:/bin", "BP_BUILDER_LIBC=gnu"]
  }
]`

	dockerSingleImage = `[
  {
    "Id": "sha256:1b2c3d",
    "RepoTags": ["localhost/offline-paketo-bk/builder:arm64-distroless-gnu"],
    "Created": "2026-12-15T23:00:00Z",
    "Architecture": "arm64",
    "Os": "linux",
    "Size": 123456789,
    "GraphDriver": {"Data": null, "Name": "overlay2"},
    "RootFS": {"Type": "layers", "Layers": ["sha256:aaa", "sha256:bbb"]},
    "Metadata": {"LastTagTime": "2026-12-15T23:00:00Z"}
  }
]`

	podmanManifestList = `[
  {
    "Id": "sha256:index01",
    "Digest": "sha256:index02",
    "RepoTags": ["localhost/offline-paketo-bk/builder:distroless-gnu"],
    "ManifestType": "application/vnd.oci.image.index.v1+json",
    "Architecture": "",
    "Os": "",
    "Size": -1,
    "GraphDriver": {"Name": "", "Data": null},
    "RootFS": {"Type": "", "Layers": null},
    "Manifests": [
      {"Digest": "sha256:amd64one", "Platform": {"architecture": "amd64", "os": "linux"}},
      {"Digest": "sha256:arm64one", "Platform": {"architecture": "arm64", "os": "linux"}}
    ]
  }
]`

	dockerManifestList = `[
  {
    "Id": "sha256:index01",
    "RepoTags": ["localhost/offline-paketo-bk/builder:distroless-gnu"],
    "Created": "2026-12-15T23:00:00Z",
    "Architecture": "amd64",
    "Os": "linux",
    "Size": -1,
    "GraphDriver": {"Data": null, "Name": null},
    "RootFS": {"Type": "layers", "Layers": null},
    "Metadata": {"LastTagTime": "2026-12-15T23:00:00Z"}
  }
]`

	podmanSingleManifestList = `[
  {
    "Id": "sha256:index01",
    "RepoTags": ["localhost/offline-paketo-bk/builder:arm64-distroless-gnu"],
    "ManifestType": "application/vnd.oci.image.index.v1+json",
    "Size": -1,
    "RootFS": {"Type": "", "Layers": null},
    "Manifests": [
      {"Digest": "sha256:arm64one", "Platform": {"architecture": "arm64", "os": "linux"}}
    ]
  }
]`
)

func TestParseImageEnv(t *testing.T) {
	got := parseImageEnv([]string{
		"PATH=/usr/bin:/bin",
		"BP_BUILDER_LIBC=gnu",
		"EMPTY=",
		"NOT_A_PAIR",
	})
	want := map[string]string{
		"PATH":            "/usr/bin:/bin",
		"BP_BUILDER_LIBC": "gnu",
		"EMPTY":           "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseImageEnv = %v, want %v", got, want)
	}
	if got := parseImageEnv(nil); got != nil {
		t.Fatalf("parseImageEnv(nil) = %v, want nil", got)
	}
}

func TestParseImageInspect(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  string
		want ImageInspect
	}{
		{"podman 单架构镜像", podmanSingleImage, ImageInspect{
			Platform: model.Platform{OS: "linux", Arch: "arm64"},
			Labels:   map[string]string{"io.buildpacks.base.distro.name": "debian"},
			Env:      map[string]string{"PATH": "/usr/bin:/bin", "BP_BUILDER_LIBC": "gnu"},
		}},
		{"docker 单架构镜像", dockerSingleImage, ImageInspect{
			Platform: model.Platform{OS: "linux", Arch: "arm64"},
		}},
		{"podman 多架构清单（不猜）", podmanManifestList, ImageInspect{}},
		{"docker 多架构清单（不猜）", dockerManifestList, ImageInspect{}},
		{"podman 清单只有一个架构", podmanSingleManifestList, ImageInspect{
			Platform: model.Platform{OS: "linux", Arch: "arm64"},
		}},
		{"空输出", "", ImageInspect{}},
		{"非法 JSON", "not json", ImageInspect{}},
		{"空数组", "[]", ImageInspect{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseImageInspect(tc.out)
			if got.Platform != tc.want.Platform {
				t.Fatalf("parseImageInspect = %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(got.Labels, tc.want.Labels) {
				t.Fatalf("labels = %v, want %v", got.Labels, tc.want.Labels)
			}
			if !reflect.DeepEqual(got.Env, tc.want.Env) {
				t.Fatalf("env = %v, want %v", got.Env, tc.want.Env)
			}
		})
	}
}
