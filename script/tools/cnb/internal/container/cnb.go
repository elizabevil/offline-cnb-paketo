package container

// cnb 是容器操作的第三种编码：把同一个请求交给 cnb 二进制，由 cnb 内部
// 再去调 podman/docker（见 internal/cli 的 image 命令）。
//
// 进程边界，不是 import 环：调用方执行 cnb 二进制，cnb 二进制执行容器运行时。
// 这条链的好处是"实际执行什么"完全显式——配置里声明可执行文件，plan 打印
// 的就是那条命令行。
//
// 参数名与顺序都跟 podman/docker 的编码一致（见 const.go 与 build.go），
// 同一个请求三种编码读起来一样；差别只剩容器运行时本身没有的几处：

//	cnb image build --file F --tag T --platform P --build-arg K=V
//	                  --build-context n=p <ctx-dir>
//	podman build     --file F --tag T --platform P --build-arg K=V
//	                  --build-context n=p <ctx-dir>
//
//	cnb image save --archive A [--format F] [--checksum] <image>...
//	podman save     --format F -o A <image>...
//
// 差别：
//   - --cli：cnb 特有（选容器运行时；podman/docker 自己就是运行时）
//   - --archive 与 -o：docker 没有 --output 长形式，统一不了
//   - --checksum：cnb 特有（写 <archive>.sha256 旁文件）
//   - 归档格式名 --format：三者一致

// cnb 的子命令名。
const (
	// CNBSubcommandImage 是 cnb 的 image 子命令。
	CNBSubcommandImage = "image"
	// CNBSubcommandBuild 是 image 的 build 子命令。
	CNBSubcommandBuild = "build"
	// CNBSubcommandSave 是 image 的 save 子命令。
	CNBSubcommandSave = "save"
)

// CNBBuildArgs 把构建镜像的请求编码成 cnb 命令行（只拼不执行）。
//
// 请求的语义与 podman/docker 同一套（BuildOptions）。
func CNBBuildArgs(command string, o BuildOptions) []string {
	args := []string{command, CNBSubcommandImage, CNBSubcommandBuild, argFlag(FlagCLI), CLIAuto}
	args = append(args, buildArgs(o)...)
	// 构建上下文目录用位置参数（podman/docker 的做法）。
	ctxDir := o.Context
	if ctxDir == "" {
		ctxDir = "."
	}
	return append(args, ctxDir)
}

// CNBSaveArgs 把导出镜像归档的请求编码成 cnb 命令行（只拼不执行）。
func CNBSaveArgs(command string, images []string, archive, format string, checksum bool) []string {
	args := []string{command, CNBSubcommandImage, CNBSubcommandSave, argFlag(FlagCLI), CLIAuto}
	if archive != "" {
		args = append(args, argFlag(FlagArchive), archive)
	}
	if format != "" {
		args = append(args, argFlag(FlagFormat), format)
	}
	if checksum {
		args = append(args, argFlag(FlagChecksum))
	}
	// 镜像列表用位置参数（podman/docker 的做法）。
	return append(args, images...)
}
