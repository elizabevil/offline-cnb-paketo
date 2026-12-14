package lifecycle

import (
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	cnblog "learn-cnb-paketo/tools/cnb/internal/log"
	"learn-cnb-paketo/tools/cnb/internal/spec/imagefmt"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// PrepareRunImage 把 run 镜像预置到 layout 目录，返回 layout 内的引用
// （形如 <repo>@sha256:<config digest>）。
//
// layout 目录按「一镜像一目录」的标准 OCI layout 组织：
//
//	<layout>/<registry>/<repo>/<tag|sha256/<digest>>/index.json
func PrepareRunImage(layoutDir, runRef, runArchive string) (string, error) {
	if runArchive == "" {
		return "", &errs.Missing{What: "run image archive for layout export"}
	}
	ref, err := protocol.ParseImageRef(runRef)
	if err != nil {
		return "", err
	}
	repo := ref.Name()

	img, _, err := imagefmt.Open(runArchive)
	if err != nil {
		return "", errs.Wrap("read run image", err)
	}
	cfgDigest, err := img.V1.ConfigName()
	if err != nil {
		return "", errs.Wrap("read run image config", err)
	}
	hex := strings.TrimPrefix(cfgDigest.String(), "sha256:")

	target := filepath.Join(layoutDir, repo, "sha256", hex)
	if err := os.RemoveAll(target); err != nil {
		return "", err
	}
	if err := img.Write(imagefmt.FormatOCILayout, target); err != nil {
		return "", errs.Wrap("write run image to layout", err)
	}
	refStr := repo + "@sha256:" + hex
	cnblog.Info("run image prepared", "ref", refStr, "path", target)
	return refStr, nil
}
