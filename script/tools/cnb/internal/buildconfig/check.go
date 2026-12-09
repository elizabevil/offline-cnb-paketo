// Package buildconfig 校验 build-vars.toml 的字段与规则。
package buildconfig

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

var (
	nameRe   = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	kinds    = map[string]bool{kindContract: true, kindRuntimeVersion: true, kindInfra: true, kindTool: true}
	types    = map[string]bool{typeString: true, typeURL: true, typeInt: true, typeBool: true, typeDuration: true, typeEnum: true}
	phases   = map[string]bool{phaseHost: true, phaseBuild: true}
	policies = map[string]bool{policyNone: true, policyBuildpack: true, policyTool: true}
)

// Check 校验注册表。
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
		if !kinds[v.Kind] {
			errs = append(errs, v.Name+": invalid kind "+v.Kind)
		}
		if !types[v.Type] {
			errs = append(errs, v.Name+": invalid type "+v.Type)
		}
		if !phases[v.Phase] {
			errs = append(errs, v.Name+": invalid phase "+v.Phase)
		}
		if !policies[v.DefaultPolicy] {
			errs = append(errs, v.Name+": invalid default_policy "+v.DefaultPolicy)
		}
		if len(v.AllowedSources) == 0 {
			errs = append(errs, v.Name+": allowed_sources required")
		}
		if len(v.Readers) == 0 {
			errs = append(errs, v.Name+": readers required")
		}
		if v.Kind == kindContract && (len(v.AllowedSources) != 1 || v.AllowedSources[0] != sourceLifecycle) {
			errs = append(errs, v.Name+": contract must only allow lifecycle")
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

// CheckValues 校验 env 值是否符合注册表；unknown 仅 strict 报错。
func CheckValues(f *buildconfig.Config, env map[string]string, strict bool) []string {
	byName := map[string]buildconfig.Var{}
	for _, v := range f.Var {
		byName[v.Name] = v
	}
	var errs []string
	for k, val := range env {
		v, ok := byName[k]
		if !ok {
			if strict {
				errs = append(errs, "unregistered variable: "+k)
			}
			continue
		}
		errs = append(errs, validateValue(v, val)...)
	}
	return errs
}

func validateValue(v buildconfig.Var, val string) []string {
	var errs []string
	switch v.Type {
	case typeURL:
		if !strings.HasPrefix(val, "http://") && !strings.HasPrefix(val, "https://") && !strings.HasPrefix(val, protocol.FileURLScheme) {
			errs = append(errs, v.Name+": invalid url")
		}
	case typeInt:
		if _, err := strconv.Atoi(val); err != nil {
			errs = append(errs, v.Name+": invalid int")
		}
	case typeBool:
		if _, err := strconv.ParseBool(val); err != nil {
			errs = append(errs, v.Name+": invalid bool")
		}
	case typeEnum:
		ok := false
		for _, e := range v.Validation.Enum {
			if e == val {
				ok = true
			}
		}
		if !ok {
			errs = append(errs, v.Name+": invalid enum")
		}
	}
	if v.Validation.Pattern != "" {
		re, err := regexp.Compile(v.Validation.Pattern)
		if err != nil {
			errs = append(errs, v.Name+": invalid pattern")
		} else if !re.MatchString(val) {
			errs = append(errs, v.Name+": pattern mismatch")
		}
	}
	return errs
}
