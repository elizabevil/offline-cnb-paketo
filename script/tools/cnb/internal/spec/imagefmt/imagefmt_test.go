package imagefmt

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
)

// writeLayerTar 生成一个只含单个文件的层 tar。
func writeLayerTar(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "layer.tar")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	tw := tar.NewWriter(f)
	body := []byte("hello")
	if err := tw.WriteHeader(&tar.Header{Name: "app/hello.txt", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// sampleImage 构造带 created / history / 标签的镜像。
func sampleImage(t *testing.T, dir string) *Image {
	t.Helper()
	layer, err := tarball.LayerFromFile(writeLayerTar(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	img, err = mutate.ConfigFile(img, &v1.ConfigFile{
		Created:      v1.Time{Time: created},
		Architecture: "amd64",
		OS:           "linux",
		Config: v1.Config{
			Entrypoint: []string{"/cnb/process/web"},
			WorkingDir: "/app",
			Env:        []string{"HOME=/app"},
		},
		History: []v1.History{{Created: v1.Time{Time: created}, CreatedBy: "test"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Image{V1: img, RepoTags: []string{"bk_cmdb_saas/web:1.0"}}
}

func TestLayoutRoundTrip(t *testing.T) {
	src := t.TempDir()
	img := sampleImage(t, src)
	if err := img.Write(FormatOCILayout, filepath.Join(src, "oci")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{FileIndexJSON, FileOCILayout, "manifest.json", "repositories"} {
		if _, err := os.Stat(filepath.Join(src, "oci", name)); err != nil {
			t.Fatalf("缺少 %s: %v", name, err)
		}
	}

	got, format, err := Open(filepath.Join(src, "oci"))
	if err != nil {
		t.Fatal(err)
	}
	if format != FormatOCILayout {
		t.Fatalf("格式探测错误: %s", format)
	}
	assertSameConfig(t, img.V1, got.V1)
	if len(got.RepoTags) == 0 || got.RepoTags[0] != "bk_cmdb_saas/web:1.0" {
		t.Fatalf("标签丢失: %v", got.RepoTags)
	}
}

func TestTarballRoundTrip(t *testing.T) {
	src := t.TempDir()
	img := sampleImage(t, src)
	dest := filepath.Join(src, "image.tar")
	if err := img.Write(FormatDockerArchive, dest); err != nil {
		t.Fatal(err)
	}

	got, format, err := Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	if format != FormatDockerArchive {
		t.Fatalf("格式探测错误: %s", format)
	}
	assertSameConfig(t, img.V1, got.V1)
	if len(got.RepoTags) == 0 || got.RepoTags[0] != "bk_cmdb_saas/web:1.0" {
		t.Fatalf("标签丢失: %v", got.RepoTags)
	}
}

// assertSameConfig 断言 config 原始字节一致（created / history 不丢）。
func assertSameConfig(t *testing.T, want, got v1.Image) {
	t.Helper()
	wantRaw, err := want.RawConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	gotRaw, err := got.RawConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wantRaw, gotRaw) {
		t.Fatalf("config 字节不一致:\nwant %s\ngot  %s", wantRaw, gotRaw)
	}
}

// 归档里有多个镜像时不能静默取第一个：要么明确报错并列出候选，要么按指定
// 的摘要/标签打开。
func TestMultiImageLayoutIsNotSilentlyTruncated(t *testing.T) {
	dir := t.TempDir()
	lp, err := layout.Write(dir, empty.Index)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"demo/one:latest", "demo/two:latest"} {
		img, err := random.Image(64, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := lp.AppendImage(img, layout.WithAnnotations(map[string]string{
			"io.containerd.image.name": name,
		})); err != nil {
			t.Fatal(err)
		}
	}

	items, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("List = %d items, want 2: %+v", len(items), items)
	}

	// Open 必须报错并说明怎么选。
	if _, _, err := Open(dir); err == nil {
		t.Fatal("多镜像归档不应被静默取第一个")
	}

	// 按摘要打开指定的镜像。
	img, _, err := OpenSelect(dir, items[0].Digest)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.RepoTags) == 0 {
		t.Errorf("选中的镜像没有标签: %+v", img)
	}
}
