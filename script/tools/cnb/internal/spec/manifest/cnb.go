package manifest

// CNB 与仓库共享的常量（原 internal/cnbconst）。
const (
	// PlatformAMD64 / PlatformARM64 是物料目录与 --platform 的取值。
	PlatformAMD64 = "linux-amd64"
	PlatformARM64 = "linux-arm64"

	// DefaultManifestName / DefaultLockName / DefaultBundle 是仓库默认名。
	DefaultManifestName = "assets.toml"
	DefaultLockName     = "assets.lock.toml"
	DefaultBundle       = "bundle"
)
