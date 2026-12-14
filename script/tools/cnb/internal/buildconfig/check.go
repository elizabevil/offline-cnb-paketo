// Package buildconfig 校验 build-vars.toml 的字段与规则。
package buildconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
)

var (
	nameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	owners = map[string]bool{
		buildconfig.OwnerPaketoOfficial: true,
		buildconfig.OwnerPaketoOffline:  true,
		buildconfig.OwnerCNBSpec:        true,
		buildconfig.OwnerCNBOffline:     true,
		buildconfig.OwnerTool:           true,
		buildconfig.OwnerStandard:       true,
		buildconfig.OwnerBKPlatform:     true,
	}
	// specialReaders 是 readers 里的合法特殊值；其余必须像 buildpack 目录名。
	specialReaders = map[string]bool{
		buildconfig.ReaderAll:       true,
		buildconfig.ReaderCNB:       true,
		buildconfig.ReaderLifecycle: true,
	}
	buildpackNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// Check 校验登记表本身（不涉及文件系统）。
func Check(f *buildconfig.Config) []string {
	var errs []string
	seen := map[string]bool{}
	for _, v := range f.Var {
		if !nameRe.MatchString(v.Name) {
			errs = append(errs, "invalid name: "+v.Name)
		}
		if seen[v.Name] {
			errs = append(errs, "duplicate name: "+v.Name)
		}
		seen[v.Name] = true
		if strings.TrimSpace(v.Description) == "" {
			errs = append(errs, v.Name+": description required")
		}
		if !owners[v.Owner] {
			errs = append(errs, v.Name+": invalid owner "+v.Owner)
		}
		if len(v.Readers) == 0 {
			errs = append(errs, v.Name+": readers required")
		}
		for _, r := range v.Readers {
			if specialReaders[r] || buildpackNameRe.MatchString(r) {
				continue
			}
			errs = append(errs, v.Name+": invalid reader "+r)
		}
	}
	// alias 不能与任何已登记的 name 冲突（否则同一个名字有两种解释）
	for _, v := range f.Var {
		for _, a := range v.Aliases {
			if seen[a] {
				errs = append(errs, v.Name+": alias "+a+" conflicts with a registered name")
			}
			if !nameRe.MatchString(a) {
				errs = append(errs, v.Name+": invalid alias "+a)
			}
		}
	}
	return errs
}

// CheckReaders 校验 readers 里的 buildpack 目录名确实存在。
func CheckReaders(repo string, f *buildconfig.Config) []string {
	var errs []string
	for _, v := range f.Var {
		for _, r := range v.Readers {
			if specialReaders[r] {
				continue
			}
			dir := filepath.Join(repo, "buildpacks", "paketo", r)
			if !isDir(dir) {
				errs = append(errs, v.Name+": reader "+r+" not found under buildpacks/paketo")
			}
		}
	}
	return errs
}

// List 返回按名称排序的变量。
func List(f *buildconfig.Config) []buildconfig.Var {
	out := append([]buildconfig.Var{}, f.Var...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// EnvFile 读取 dotenv 文件中的 KEY=VALUE。
func EnvFile(path string) (map[string]string, []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, []string{err.Error()}
	}
	out := map[string]string{}
	var errs []string
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			errs = append(errs, fmt.Sprintf("%s:%d: missing =", path, i+1))
			continue
		}
		k = strings.TrimSpace(k)
		if _, dup := out[k]; dup {
			errs = append(errs, fmt.Sprintf("%s:%d: duplicate key %s", path, i+1, k))
		}
		out[k] = strings.TrimSpace(v)
	}
	return out, errs
}

// CheckValues 校验 env 里的变量是否登记；未登记仅 strict 报错。
func CheckValues(f *buildconfig.Config, env map[string]string, strict bool) []string {
	known := map[string]bool{}
	for _, v := range f.Var {
		known[v.Name] = true
	}
	var errs []string
	for k := range env {
		if !known[k] && strict {
			errs = append(errs, "unregistered variable: "+k)
		}
	}
	sort.Strings(errs)
	return errs
}

// isDir 判断路径是否存在且为目录。
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
