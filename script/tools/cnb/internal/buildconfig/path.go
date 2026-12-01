package buildconfig

import "path/filepath"

const (
	// buildVarsDir 是 build-vars.toml 相对仓库根所在目录。
	buildVarsDir = "project"
	// buildVarsName 是构建变量注册表文件名。
	buildVarsName = "build-vars.toml"
)

// Path 返回仓库根下的 build-vars.toml 绝对路径。
func Path(root string) string {
	return filepath.Join(root, buildVarsDir, buildVarsName)
}
