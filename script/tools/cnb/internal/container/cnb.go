package container

// cnb 是容器操作的第三种编码：把同一个请求交给 cnb 二进制，由 cnb 内部
// 再去调 podman/docker（见 internal/cli 的 image 命令）。
//
// 进程边界，不是 import 环：调用方执行 cnb 二进制，cnb 二进制执行容器运行时。
// 这条链的好处是"实际执行什么"完全显式——配置里声明可执行文件，plan 打印
// 的就是那条命令行。

// cnb 的子命令与参数名。
//
// 参数名是 cnb CLI 的词汇：internal/cli 用它们定义 cobra flag，plan 用它们
// 拼命令行——一处定义，两处使用，改名不会漂。存的是裸名（cobra 里的名字），
// 命令行里由 cnbArg 加上 "--" 前缀。
const (
	// CNBSubcommandImage 是 cnb 的 image 子命令。
	CNBSubcommandImage = "image"
	// CNBSubcommandBuild 是 image 的 build 子命令。
	CNBSubcommandBuild = "build"
	// CNBSubcommandSave 是 image 的 save 子命令。
	CNBSubcommandSave = "save"

	// CNBFlagCLI 是选择容器运行时的参数（podman | docker | auto）。
	CNBFlagCLI = "cli"
	// CNBFlagFile 是 Dockerfile 路径参数。
	CNBFlagFile = "file"
	// CNBFlagTag 是镜像标签参数。
	CNBFlagTag = "tag"
	// CNBFlagBuildArg 是构建参数参数（KEY=VALUE）。
	CNBFlagBuildArg = "build-arg"
	// CNBFlagBuildContext 是命名构建上下文参数（name=path）。
	CNBFlagBuildContext = "build-context"
	// CNBFlagPlatform 是目标平台参数。
	CNBFlagPlatform = "platform"
	// CNBFlagContext 是构建上下文目录参数。
	CNBFlagContext = "context"
	// CNBFlagImage 是镜像引用参数。
	CNBFlagImage = "image"
	// CNBFlagArchive 是归档输出路径参数。
	CNBFlagArchive = "archive"
	// CNBFlagFormat 是归档格式参数。
	CNBFlagFormat = "format"
	// CNBFlagChecksum 是"同时写校验和旁文件"开关。
	CNBFlagChecksum = "checksum"
)

// cnbArg 把参数名拼成命令行里的 token（"--name"）。
func cnbArg(name string) string { return "--" + name }

// CNBBuildArgs 把构建镜像的请求编码成 cnb 命令行（只拼不执行）。
//
// 请求的语义与 podman/docker 同一套（BuildOptions），只有参数名是 cnb 的。
func CNBBuildArgs(command string, o BuildOptions) []string {
	args := []string{command, CNBSubcommandImage, CNBSubcommandBuild, cnbArg(CNBFlagCLI), CLIAuto}
	if o.File != "" {
		args = append(args, cnbArg(CNBFlagFile), o.File)
	}
	for _, t := range o.Tags {
		args = append(args, cnbArg(CNBFlagTag), t)
	}
	for _, k := range sortedKeys(o.BuildContexts) {
		args = append(args, cnbArg(CNBFlagBuildContext), k+"="+o.BuildContexts[k])
	}
	for _, a := range o.BuildArgs {
		args = append(args, cnbArg(CNBFlagBuildArg), a)
	}
	if o.Platform != "" {
		args = append(args, cnbArg(CNBFlagPlatform), o.Platform)
	}
	if o.Context != "" {
		args = append(args, cnbArg(CNBFlagContext), o.Context)
	}
	return args
}

// CNBSaveArgs 把导出镜像归档的请求编码成 cnb 命令行（只拼不执行）。
func CNBSaveArgs(command string, images []string, archive, format string, checksum bool) []string {
	args := []string{command, CNBSubcommandImage, CNBSubcommandSave, cnbArg(CNBFlagCLI), CLIAuto}
	for _, img := range images {
		args = append(args, cnbArg(CNBFlagImage), img)
	}
	if archive != "" {
		args = append(args, cnbArg(CNBFlagArchive), archive)
	}
	if format != "" {
		args = append(args, cnbArg(CNBFlagFormat), format)
	}
	if checksum {
		args = append(args, cnbArg(CNBFlagChecksum))
	}
	return args
}
