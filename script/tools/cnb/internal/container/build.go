package container

// buildArgs 返回 podman/docker 共用的构建参数。
func buildArgs(o BuildOptions) []string {
	args := make([]string, 0, len(o.BuildArgs)*2+len(o.Tags)*2+8)
	if o.File != "" {
		args = append(args, flagFile, o.File)
	}
	for _, t := range o.Tags {
		args = append(args, flagTag, t)
	}
	if o.Platform != "" {
		args = append(args, flagPlatform, o.Platform)
	}
	for _, a := range o.BuildArgs {
		args = append(args, flagBuildArg, a)
	}
	for _, k := range sortedKeys(o.BuildContexts) {
		args = append(args, flagContext, k+"="+o.BuildContexts[k])
	}
	return args
}
