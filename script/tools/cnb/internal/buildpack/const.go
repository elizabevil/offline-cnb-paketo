package buildpack

import "learn-cnb-paketo/tools/cnb/internal/fsutil"

const (
	buildpackFile = "buildpack.toml"

	// BinDir 是 buildpack 的入口目录。
	BinDir = "bin"
	// BuildScript 是 buildpack 的构建脚本名（layout 注入共享脚本时识别）。
	BuildScript = "build"

	// sharedDirName 是公共 shell 库目录（<src>/common），由镜像铺到 /cnb/share/shell。
	sharedDirName = "common"
	// vendorDirName 是 vendored 官方二进制目录（<src>/../vendor）。
	vendorDirName = "vendor"
	layoutCopy    = "COPY --from=buildpacks / /cnb/buildpacks/"

	dirMode  = fsutil.DirMode
	fileMode = fsutil.FileMode
	execMode = fsutil.ExecMode
	execMask = 0o111
)
