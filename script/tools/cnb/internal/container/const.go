package container

import (
	"time"

	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

const (
	// CLIPodman 是 podman CLI 名称。
	CLIPodman = "podman"
	// CLIDocker 是 docker CLI 名称。
	CLIDocker = "docker"
	// CLIAuto 表示自动检测。
	CLIAuto = "auto"

	// ShortTimeout 是查询类操作默认超时。
	ShortTimeout = time.Minute
	// PushTimeout 是推送类操作默认超时。
	PushTimeout = 30 * time.Minute
	// DockerTransport 是 docker manifest 的 transport 前缀。
	DockerTransport = "docker://"
	// OCIArchiveTransport 是 skopeo 写单文件 OCI 归档时的 transport 前缀。
	OCIArchiveTransport = FormatOCIArchive + ":"

	// TestTimeout 是测试用短超时。
	TestTimeout = time.Second

	// FormatOCIArchive 是 podman 的 OCI 单文件归档格式。
	FormatOCIArchive = "oci-archive"
	// FormatDockerArchive 是 Docker 兼容的多镜像归档格式（与 imagefmt 共用）。
	FormatDockerArchive = protocol.FormatDockerArchive
)

const (
	commandBuild  = "build"
	commandBuildx = "buildx"
	flagFile      = "-f"
	flagTag       = "-t"
	flagPlatform  = "--platform"
	flagBuildArg  = "--build-arg"
	flagContext   = "--build-context"
	flagLoad      = "--load"
)
