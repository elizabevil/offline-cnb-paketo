package container

// buildArgs 返回 podman/docker 共用的构建参数。
//
// 参数名与顺序与 cnb 的编码一致（见 cnb.go）：同一个请求，三种编码读起来一样。
func buildArgs(o BuildOptions) []string {
	args := make([]string, 0, len(o.BuildArgs)*2+len(o.Tags)*2+8)
	if o.File != "" {
		args = append(args, argFlag(FlagFile), o.File)
	}
	for _, t := range o.Tags {
		args = append(args, argFlag(FlagTag), t)
	}
	if o.Platform != "" {
		args = append(args, argFlag(FlagPlatform), o.Platform)
	}
	for _, a := range o.BuildArgs {
		args = append(args, argFlag(FlagBuildArg), a)
	}
	for _, k := range sortedKeys(o.BuildContexts) {
		args = append(args, argFlag(FlagBuildContext), k+"="+o.BuildContexts[k])
	}
	return args
}
