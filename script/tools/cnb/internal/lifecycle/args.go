package lifecycle

import "path/filepath"

// args 收集 lifecycle 的命令行参数（顺序即参数顺序）。
//
// 每个参数一个方法：参数名（协议字面量，见 const.go）与取值格式都封在
// 这里，调用处只说"要哪个参数"。
type args []string

// optional 追加 "-<flag>=<value>"，值为空则跳过（真·可选参数）。
func (a *args) optional(flag, value string) {
	if value != "" {
		a.always(flag, value)
	}
}

// always 追加 "-<flag>=<value>"，值为空也追加：必填参数缺失时由 lifecycle
// 报错，而不是被悄悄丢掉。
func (a *args) always(flag, value string) {
	*a = append(*a, "-"+flag+"="+value)
}

// toggle 追加布尔开关参数（"-<flag>"）。
func (a *args) toggle(flag string) {
	*a = append(*a, "-"+flag)
}

// positional 追加位置参数（例如输出镜像名）。
func (a *args) positional(value string) {
	if value != "" {
		*a = append(*a, value)
	}
}

// ── lifecycle 的参数 ───────────────────────────────────────────────────

// layers 追加层目录参数。
func (a *args) layers(dir string) { a.optional(flagLayers, dir) }

// app 追加应用目录参数。
func (a *args) app(dir string) { a.optional(flagApp, dir) }

// platform 追加平台目录参数。
func (a *args) platform(dir string) { a.optional(flagPlatform, dir) }

// order 追加 order 文件参数。
func (a *args) order(path string) { a.optional(flagOrder, path) }

// runImage 追加 run 镜像参数。
func (a *args) runImage(ref string) { a.optional(flagRunImage, ref) }

// layout 追加 layout 模式开关。
func (a *args) layout() { a.toggle(flagLayout) }

// layoutDir 追加 layout 输出目录参数。
func (a *args) layoutDir(dir string) { a.optional(flagLayoutDir, dir) }

// daemon 追加 daemon 模式开关。
func (a *args) daemon() { a.toggle(flagDaemon) }

// cacheDir 追加缓存目录参数。
func (a *args) cacheDir(dir string) { a.optional(flagCacheDir, dir) }

// cacheImage 追加缓存镜像参数。
func (a *args) cacheImage(ref string) { a.optional(flagCacheImage, ref) }

// group 追加 group 文件参数。
func (a *args) group(path string) { a.optional(flagGroup, path) }

// outputImage 追加输出镜像名（位置参数）。
func (a *args) outputImage(ref string) { a.positional(ref) }

// common is shared by detect and build.
func (c *Config) common() args {
	var a args
	a.layers(c.Paths.Layers)
	a.app(c.Paths.App)
	a.platform(c.Paths.Platform)
	return a
}

// detectArgs builds detector flags.
func (c *Config) detectArgs() []string {
	a := c.common()
	order := c.Build.Order
	if c.Build.Required != "" {
		order = filepath.Join(c.Paths.Layers, OrderFileName)
	}
	a.order(order)
	return a
}

// buildArgs builds builder flags.
func (c *Config) buildArgs() []string { return c.common() }

// analyzeArgs builds analyzer flags.
//
// The analyzer always talks to the daemon: it records run image metadata in
// analyzed.toml, while layout mode would look for the image inside a layout
// directory that has not been populated yet.
func (c *Config) analyzeArgs() []string {
	var a args
	a.layers(c.Paths.Layers)
	a.runImage(c.Export.RunImage)
	if c.usesLayout() {
		a.layout()
		a.layoutDir(c.layoutDir())
	} else {
		a.daemon()
	}
	a.outputImage(c.Export.OutputImage)
	return a
}

// cacheDir 返回层缓存目录：优先平台注入，其次 <layers>/cache
// （bksmartpacker 把宿主缓存挂到 <layers>/cache，与 lifecycle 默认一致）。
func (c *Config) cacheDir() string {
	if c.Export.CacheDir != "" {
		return c.Export.CacheDir
	}
	if c.Paths.Layers != "" {
		return filepath.Join(c.Paths.Layers, "cache")
	}
	return ""
}

// layoutDir returns the OCI layout output directory.
func (c *Config) layoutDir() string {
	if c.Export.LayoutDir != "" {
		return c.Export.LayoutDir
	}
	return defaultLayoutDir
}

// usesLayout reports whether the export mode writes an OCI layout.
func (c *Config) usesLayout() bool {
	return c.Export.Mode == ExportLayout || c.Export.Mode == ""
}

// restoreArgs builds restorer flags.
//
// 补上这一阶段才能让 cache = true 的层真正被复用：exporter 每轮把这类层写成
// <cache>/committed/<sha>.tar，restorer 负责在下一轮解回 /layers。
func (c *Config) restoreArgs() []string {
	var a args
	a.layers(c.Paths.Layers)
	a.cacheDir(c.cacheDir())
	a.cacheImage(c.Export.CacheImage)
	a.group(filepath.Join(c.Paths.Layers, GroupFileName))
	return a
}

// exportArgs builds exporter flags.
func (c *Config) exportArgs() []string {
	var a args
	a.layers(c.Paths.Layers)
	a.app(c.Paths.App)
	switch {
	case c.usesLayout():
		a.layout()
		a.layoutDir(c.layoutDir())
	case c.Export.Mode == ExportDaemon:
		a.daemon()
		// Layout mode takes run image data from analyzed.toml, so only daemon
		// mode passes -run-image.
		a.runImage(c.Export.RunImage)
	case c.Export.Mode == ExportNone:
		// Nothing to export; the caller must not run the exporter.
	}
	a.cacheDir(c.cacheDir())
	a.cacheImage(c.Export.CacheImage)
	a.outputImage(c.Export.OutputImage)
	return a
}
