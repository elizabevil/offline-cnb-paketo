package imagefmt

import (
	"io"
	"os"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/tarball"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// writeTarball 写出 docker-archive tar。
func (img *Image) writeTarball(dest string) error {
	ref, err := name.ParseReference(img.repoTags()[0])
	if err != nil {
		return &errs.Invalid{Field: "repo tag", Value: img.repoTags()[0], Reason: err.Error()}
	}
	if err := tarball.WriteToFile(dest, ref, img.V1); err != nil {
		return errs.Wrap("write docker-archive", err)
	}
	return nil
}

// readTarballManifests 读取 docker-archive 的 manifest.json 条目（可以有多个镜像）。
func readTarballManifests(path string) (tarball.Manifest, error) {
	entries, err := tarball.LoadManifest(func() (io.ReadCloser, error) { return os.Open(path) })
	if err != nil {
		return nil, errs.Wrap("read docker-archive manifest", err)
	}
	return entries, nil
}

// tarballTags 读取 docker-archive 中全部条目的 RepoTags。
func tarballTags(path string) ([]string, error) {
	entries, err := readTarballManifests(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range entries {
		out = append(out, m.RepoTags...)
	}
	return out, nil
}
