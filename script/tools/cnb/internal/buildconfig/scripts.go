package buildconfig

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
)

// scriptRefRe 匹配 shell 脚本里的变量引用：$VAR 与 ${VAR}（含 ${VAR:-default}）。
var scriptRefRe = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*)[^}]*\}|\$([A-Z][A-Z0-9_]*)`)

// scriptInternalVars 是脚本里出现、但不属于"构建期变量登记"的名字。
//
// 判据：不是"构建期变量"契约的一部分 —— shell 内置、工具链自带、脚本内部
// 临时变量、平台私有（BK）。
var scriptInternalVars = map[string]bool{
	// shell 内置
	"HOME": true, "IFS": true, "PATH": true, "PWD": true,
	// Go 工具链自带
	"GOCACHE": true, "GOFLAGS": true, "GOMODCACHE": true, "GOROOT": true,
	// uv.sh 自己解析出来的内部变量
	"UV_BIN": true, "UV_CACHE_DIR": true, "UV_LINK_MODE": true,
	// 脚本内部临时变量
	"CPYTHON_INSTALL_TIMEOUT": true, "FNM_PATH": true,
}

// CheckScriptRefs 扫 buildpacks 的 shell 脚本，要求引用的变量都已登记。
func CheckScriptRefs(repo string, f *buildconfig.Config) []string {
	known := map[string]bool{}
	for _, v := range f.Var {
		known[v.Name] = true
	}
	bins, _ := filepath.Glob(filepath.Join(repo, "buildpacks", "paketo", "*", "bin", "*"))
	common, _ := filepath.Glob(filepath.Join(repo, "buildpacks", "paketo", "common", "*.sh"))
	files := make([]string, 0, len(bins)+len(common))
	files = append(files, bins...)
	files = append(files, common...)
	sort.Strings(files)

	missing := map[string]bool{}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, m := range scriptRefRe.FindAllSubmatch(data, -1) {
			name := string(m[1])
			if name == "" {
				name = string(m[2])
			}
			if known[name] || scriptInternalVars[name] {
				continue
			}
			missing[name] = true
		}
	}
	errs := make([]string, 0, len(missing))
	for name := range missing {
		errs = append(errs, "variable referenced in scripts but not registered: "+name)
	}
	sort.Strings(errs)
	return errs
}
