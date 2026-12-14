// Package lifecycle 执行 CNB lifecycle 阶段（detect/analyze/restore/build/export）。
// 本包不假设任何目录布局：路径、二进制位置、平台与用户全部由调用方给出。
package lifecycle

import "learn-cnb-paketo/tools/cnb/internal/spec/protocol"

// 阶段名与文件约定（与 CNB 规范一致，不是本项目特有）。
const (
	PhaseDetect  = "detect"
	PhaseBuild   = "build"
	PhaseAnalyze = "analyze"
	PhaseRestore = "restore"
	PhaseExport  = "export"

	// OrderFileName 是 lifecycle 读取的 order 文件名。
	OrderFileName = "order.toml"
	// GroupFileName 是 detector 写出的 group 文件名（restorer 据此恢复层）。
	GroupFileName = "group.toml"

	// UserDatabase 是查询用户 uid/gid 的文件。
	UserDatabase = "/etc/passwd"

	// 传给 lifecycle/buildpack 的环境变量名（定义在 protocol 包）。
	envPlatformAPI  = protocol.PlatformAPI
	envAppDir       = protocol.AppDir
	envLayersDir    = protocol.LayersDir
	envPlatformDir  = protocol.PlatformDir
	envExperimental = protocol.ExperimentalMode

	// FileURLScheme 是本地源码的 URL 前缀。
	FileURLScheme = protocol.FileURLScheme
)

// lifecycle 各阶段的命令行参数名（lifecycle 的 CLI 协议）。
//
// 参数名的拼法由 lifecycle 决定（"-<name>=<value>"），本包只按顺序拼出来；
// 取值的可选性由 args 的方法决定（optional 跳过空值，always 保留）。
const (
	flagLayers     = "layers"
	flagApp        = "app"
	flagPlatform   = "platform"
	flagOrder      = "order"
	flagRunImage   = "run-image"
	flagLayout     = "layout"
	flagLayoutDir  = "layout-dir"
	flagDaemon     = "daemon"
	flagCacheDir   = "cache-dir"
	flagCacheImage = "cache-image"
	flagGroup      = "group"
)
