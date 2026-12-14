package imagefmt

import (
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// openLayoutDigest 打开 OCI layout 里指定摘要的镜像。
func openLayoutDigest(dir, digest string) (*Image, error) {
	lp, err := layout.FromPath(dir)
	if err != nil {
		return nil, errs.Wrap("read oci layout", err)
	}
	idx, err := lp.ImageIndex()
	if err != nil {
		return nil, errs.Wrap("read index", err)
	}
	ref, err := v1.NewHash(digest)
	if err != nil {
		return nil, &errs.Invalid{Field: FieldImage, Value: digest, Reason: "not a digest"}
	}
	img, err := idx.Image(ref)
	if err != nil {
		return nil, errs.Wrap("read image "+digest, err)
	}
	man, err := idx.IndexManifest()
	if err != nil {
		return nil, errs.Wrap("parse index", err)
	}
	imgRepoTags := []string{}
	for _, desc := range man.Manifests {
		if desc.Digest != ref {
			continue
		}
		if name := desc.Annotations[containerdNameAnnotation]; name != "" {
			imgRepoTags = append(imgRepoTags, strings.TrimPrefix(name, protocol.DockerHubPrefix))
		}
	}
	return &Image{V1: img, RepoTags: imgRepoTags}, nil
}

// openLayout 读取 OCI layout 目录里的第一个镜像。
// openLayout 读取 OCI layout 目录里的唯一镜像。
//
// 索引里有多个 manifest（多镜像索引，或多架构索引的每架构一条）时**不静默取
// 第一个**——报错并列出可选，避免"以为读到了 A、其实是 B"。
func openLayout(dir string) (*Image, error) {
	items, err := listLayout(dir)
	if err != nil {
		return nil, err
	}
	switch len(items) {
	case 0:
		return nil, &errs.Invalid{Field: FileIndexJSON, Value: dir, Reason: "empty index"}
	case 1:
	default:
		return nil, &errs.Invalid{
			Field:  FileIndexJSON,
			Value:  dir,
			Reason: "index holds " + itoa(len(items)) + " images; pick one with --image <digest>: " + describeAll(items),
		}
	}
	return openLayoutDigest(dir, items[0].Digest)
}

// writeLayout 写出 OCI layout 目录，并补 docker 兼容文件。
func (img *Image) writeLayout(dest string) error {
	lp, err := layout.Write(dest, empty.Index)
	if err != nil {
		return errs.Wrap("write oci layout", err)
	}
	ann, err := manifestAnnotations(img.repoTags()[0])
	if err != nil {
		return err
	}
	if err := lp.AppendImage(img.V1, layout.WithAnnotations(ann)); err != nil {
		return errs.Wrap("append image", err)
	}
	return writeCompatFiles(dest, img)
}

// isLayoutDir 判断目录是否包含 OCI layout 标记。
