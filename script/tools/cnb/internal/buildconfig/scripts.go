package buildconfig

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
)

var (
	// scriptRefRe 匹配 shell 脚本里的变量引用：$VAR 与 ${VAR}（含 ${VAR:-default}）。
	scriptRefRe = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*)[^}]*\}|\$([A-Z][A-Z0-9_]*)`)
	// scriptAssignRe 匹配脚本自己的赋值：VAR= / export VAR= / local VAR= / readonly VAR=。
	scriptAssignRe = regexp.MustCompile(`(?m)^\s*(?:export\s+|local\s+|readonly\s+)?([A-Z][A-Z0-9_]*)=`)
	// scriptForRe 匹配循环变量：for VAR in …
	scriptForRe = regexp.MustCompile(`(?m)\bfor\s+([A-Z][A-Z0-9_]*)\s+in\b`)
)

// shellBuiltinVars 是 POSIX shell 自带的环境变量。
//
// 它们属于 shell 语言而非某个项目：脚本读写它们不需要登记。
var shellBuiltinVars = map[string]bool{
	"HOME": true, "PATH": true, "IFS": true, "PWD": true,
	"TMPDIR": true, "LANG": true, "LC_ALL": true, "USER": true,
}

// CheckScriptRefs 扫 buildpacks 的 shell 脚本，要求"外部输入"都已登记。
//
// 外部输入 = 被引用、但脚本自己没赋值的变量。脚本里赋过值的（含 for 循环变量）
// 是内部变量，不需要登记。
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

	assigned := map[string]bool{}
	referenced := map[string]bool{}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, m := range scriptAssignRe.FindAllSubmatch(data, -1) {
			assigned[string(m[1])] = true
		}
		for _, m := range scriptForRe.FindAllSubmatch(data, -1) {
			assigned[string(m[1])] = true
		}
		for _, m := range scriptRefRe.FindAllSubmatch(data, -1) {
			name := string(m[1])
			if name == "" {
				name = string(m[2])
			}
			referenced[name] = true
		}
	}
	errs := make([]string, 0, len(referenced))
	for name := range referenced {
		if known[name] || assigned[name] || shellBuiltinVars[name] {
			continue
		}
		errs = append(errs, "variable referenced in scripts but not registered: "+name)
	}
	sort.Strings(errs)
	return errs
}
