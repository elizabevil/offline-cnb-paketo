package buildpack

import "learn-cnb-paketo/tools/cnb/internal/fsutil"

const (
	buildpackFile = "buildpack.toml"
	layoutCopy    = "COPY --from=buildpacks / /cnb/buildpacks/"

	dirMode  = fsutil.DirMode
	fileMode = fsutil.FileMode
	execMode = fsutil.ExecMode
	execMask = 0o111
)
