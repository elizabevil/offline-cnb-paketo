package buildpack

import "learn-cnb-paketo/tools/cnb/internal/fsutil"

const (
	buildpackFile = "buildpack.toml"

	// BinDir / BuildScript 是 layout 注入共享脚本时需要识别的入口。
	BinDir      = "bin"
	BuildScript = "build"

	// sharedDirName 是共享脚本目录（<src>/common），vendorDirName 是 vendored
	// 官方二进制目录（<src>/../vendor）。
	// sharedDirName 是公共 shell 库目录（<src>/common），由镜像铺到 /cnb/share/shell
	sharedDirName = "common"
	vendorDirName = "vendor"
	layoutCopy    = "COPY --from=buildpacks / /cnb/buildpacks/"

	dirMode  = fsutil.DirMode
	fileMode = fsutil.FileMode
	execMode = fsutil.ExecMode
	execMask = 0o111
)
