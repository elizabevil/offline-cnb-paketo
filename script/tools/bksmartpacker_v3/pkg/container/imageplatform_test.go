package container

import "testing"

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
    "Labels": {"io.buildpacks.base.distro.name": "debian"}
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

func TestParseImagePlatform(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  string
		want Platform
	}{
		{"podman 单架构镜像", podmanSingleImage, Platform{OS: "linux", Arch: "arm64"}},
		{"docker 单架构镜像", dockerSingleImage, Platform{OS: "linux", Arch: "arm64"}},
		{"podman 多架构清单（不猜）", podmanManifestList, Platform{}},
		{"docker 多架构清单（不猜）", dockerManifestList, Platform{}},
		{"podman 清单只有一个架构", podmanSingleManifestList, Platform{OS: "linux", Arch: "arm64"}},
		{"空输出", "", Platform{}},
		{"非法 JSON", "not json", Platform{}},
		{"空数组", "[]", Platform{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseImagePlatform(tc.out)
			if got != tc.want {
				t.Fatalf("parseImagePlatform = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestPlatformValidAndSlash(t *testing.T) {
	if (Platform{}).Valid() {
		t.Fatal("空平台应当无效")
	}
	if !(Platform{OS: "linux", Arch: "arm64"}).Valid() {
		t.Fatal("完整平台应当有效")
	}
	if got := (Platform{OS: "linux", Arch: "arm64"}).Slash(); got != "linux/arm64" {
		t.Fatalf("Slash = %q", got)
	}
}
