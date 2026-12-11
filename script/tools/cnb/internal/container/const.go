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
	flagLoad      = "--load"
)

// 镜像操作的参数名：podman / docker / cnb 三种编码共用同一套定义。
//
// 存的是裸名（cobra 里的名字），命令行里由 argFlag 加前缀——三者都用长形式
// （podman/docker 也有 --file/--tag），读一份就懂三份。
//
// 三者的语义一致，差别只剩容器运行时本身没有的几处（各自的编码文件里注明）：
//
//   - 构建上下文目录：三者都用位置参数
//   - 镜像列表（save）：三者都用位置参数
const (
	// FlagFile 是 Dockerfile 路径参数。
	FlagFile = "file"
	// FlagTag 是镜像标签参数。
	FlagTag = "tag"
	// FlagPlatform 是目标平台参数。
	FlagPlatform = "platform"
	// FlagBuildArg 是构建参数参数（KEY=VALUE）。
	FlagBuildArg = "build-arg"
	// FlagBuildContext 是命名构建上下文参数（name=path）。
	FlagBuildContext = "build-context"
	// FlagFormat 是归档格式参数。
	FlagFormat = "format"

	// FlagCLI 是选择容器运行时的参数（cnb 特有：podman/docker 自己就是运行时）。
	FlagCLI = "cli"
	// FlagArchive 是归档输出路径参数（cnb 用；podman/docker 用 -o，docker
	// 没有 --output 长形式，统一不了就各自保留名字）。
	FlagArchive = "archive"
	// FlagImage 是镜像引用参数（cnb 的 image 子命令；podman/docker 用位置参数）。
	FlagImage = "image"
	// FlagChecksum 是"同时写校验和旁文件"开关（cnb 特有）。
	FlagChecksum = "checksum"
)

// argFlag 把参数名拼成命令行里的 token（"--name"）。
func argFlag(name string) string { return "--" + name }
