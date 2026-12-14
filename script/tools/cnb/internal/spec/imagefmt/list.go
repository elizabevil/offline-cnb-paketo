package imagefmt

import (
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
	"strconv"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/tarball"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// itoa 是 strconv.Itoa 的短别名（错误信息里用得多）。
func itoa(n int) string { return strconv.Itoa(n) }

// describeAll 把候选镜像拼成一行，供错误信息列出。
func describeAll(items []Descriptor) string {
	parts := make([]string, 0, len(items))
	for _, d := range items {
		parts = append(parts, d.String())
	}
	return strings.Join(parts, "; ")
}

// Descriptor 描述归档里的一个镜像。
//
// 归档里可能有多个镜像（docker save 的多镜像包、OCI layout 的多镜像索引、
// 多架构索引的每架构一条 manifest）——列出它们，别只取第一个。
type Descriptor struct {
	// Digest 是 manifest 摘要（OCI layout 有；docker-archive 用 Config 路径代替）。
	Digest string
	// Platform 是平台（"linux/amd64"）；索引未声明时为空。
	Platform string
	// Name 是镜像名（来自索引注解或 RepoTags）。
	Name string
	// Tags 是标签。
	Tags []string
}

// String 返回一行人读的描述。
func (d Descriptor) String() string {
	parts := make([]string, 0, 3)
	if d.Name != "" {
		parts = append(parts, d.Name)
	}
	if d.Platform != "" {
		parts = append(parts, d.Platform)
	}
	if d.Digest != "" {
		parts = append(parts, d.Digest)
	}
	if len(parts) == 0 {
		return "(unknown)"
	}
	return strings.Join(parts, " ")
}

// List 列出归档里的全部镜像。
//
// 目录按 OCI layout 读索引；文件按 docker-archive 读 manifest.json。
func List(path string) ([]Descriptor, error) {
	isDir, err := isDirPath(path)
	if err != nil {
		return nil, err
	}
	if isDir {
		return listLayout(path)
	}
	return listTarball(path)
}

// listLayout 列出 OCI layout 索引里的镜像。
func listLayout(dir string) ([]Descriptor, error) {
	lp, err := layout.FromPath(dir)
	if err != nil {
		return nil, errs.Wrap("read oci layout", err)
	}
	idx, err := lp.ImageIndex()
	if err != nil {
		return nil, errs.Wrap("read index", err)
	}
	man, err := idx.IndexManifest()
	if err != nil {
		return nil, errs.Wrap("parse index", err)
	}
	out := make([]Descriptor, 0, len(man.Manifests))
	for _, desc := range man.Manifests {
		d := Descriptor{Digest: desc.Digest.String()}
		if desc.Platform != nil {
			d.Platform = desc.Platform.String()
		}
		if annotationsName := desc.Annotations[containerdNameAnnotation]; annotationsName != "" {
			d.Name = strings.TrimPrefix(annotationsName, protocol.DockerHubPrefix)
		}
		if tag := desc.Annotations[refNameAnnotation]; tag != "" {
			d.Tags = append(d.Tags, tag)
		}
		out = append(out, d)
	}
	return out, nil
}

// listTarball 列出 docker-archive 里的镜像（按 manifest.json 的条目）。
func listTarball(path string) ([]Descriptor, error) {
	entries, err := readTarballManifests(path)
	if err != nil {
		return nil, err
	}
	out := make([]Descriptor, 0, len(entries))
	for _, m := range entries {
		d := Descriptor{Digest: m.Config, Tags: m.RepoTags}
		if len(m.RepoTags) > 0 {
			d.Name = strings.TrimPrefix(m.RepoTags[0], protocol.DockerHubPrefix)
		}
		out = append(out, d)
	}
	return out, nil
}

// OpenSelect 打开归档里指定的那个镜像。
//
// ref 对 OCI layout 是 manifest 摘要，对 docker-archive 是标签。
func OpenSelect(path, ref string) (*Image, string, error) {
	isDir, err := isDirPath(path)
	if err != nil {
		return nil, "", err
	}
	if isDir {
		img, err := openLayoutDigest(path, ref)
		return img, FormatOCILayout, err
	}
	img, err := openTarballTag(path, ref)
	return img, FormatDockerArchive, err
}

// containerdNameAnnotation 与 refNameAnnotation 是 OCI index 的镜像名/标签注解。
const (
	containerdNameAnnotation = "io.containerd.image.name"
	refNameAnnotation        = "org.opencontainers.image.ref.name"
)

// openTarballTag 打开 docker-archive 里带该标签的镜像。
func openTarballTag(path, tag string) (*Image, error) {
	ref, err := name.NewTag(tag)
	if err != nil {
		return nil, &errs.Invalid{Field: FieldImage, Value: tag, Reason: "not a tag"}
	}
	img, err := tarball.ImageFromPath(path, &ref)
	if err != nil {
		return nil, errs.Wrap("read docker-archive", err)
	}
	tags, err := tarballTags(path)
	if err != nil {
		return nil, err
	}
	return &Image{V1: img, RepoTags: tags}, nil
}
