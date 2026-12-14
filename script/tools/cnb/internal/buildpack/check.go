package buildpack

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	speclifecycle "learn-cnb-paketo/tools/cnb/internal/spec/lifecycle"
)

var semver = regexp.MustCompile(`\b\d+\.\d+\.\d+\b`)

// Check 校验 order 与 Dockerfile 是否仍引用 buildpack.toml 的版本。
func Check(metas []Meta, order *speclifecycle.Order, dockerfile string) []string {
	known := map[string]string{}
	for _, m := range metas {
		known[m.ID] = m.Version
	}
	var errs []string
	for _, entry := range order.Order {
		for _, o := range entry.Group {
			v, ok := known[o.ID]
			if !ok {
				// order 可以引用 assets 提供的 buildpack（如 procfile）。
				continue
			}
			if o.Version != v {
				errs = append(errs, fmt.Sprintf("order %s version %s != buildpack.toml %s", o.ID, o.Version, v))
			}
		}
	}
	data, err := os.ReadFile(dockerfile)
	if err != nil {
		return append(errs, err.Error())
	}
	if !strings.Contains(string(data), layoutCopy) {
		errs = append(errs, "dockerfile must copy the generated buildpacks layout")
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "/cnb/buildpacks/") && semver.MatchString(line) {
			errs = append(errs, fmt.Sprintf("dockerfile:%d has a hardcoded buildpack version", i+1))
		}
	}
	return errs
}

// ValidateFileModes 校验 buildpack 目录的可读/可执行位。
// git 只记录可执行位，0600 这类权限差异不会被 review 发现，但镜像 COPY 会原样保留，
// 最终表现为构建用户（cnb）读不到脚本。
func ValidateFileModes(src string) []string {
	var errs []string
	// common/*.sh：构建期被 source，必须可读
	commonDir := filepath.Join(src, sharedDirName)
	if entries, err := os.ReadDir(commonDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".sh") {
				continue
			}
			info, err := e.Info()
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			if info.Mode().Perm()&0o004 == 0 {
				errs = append(errs, fmt.Sprintf("%s 不可被其他用户读（mode %o，应为 0644）",
					filepath.Join(sharedDirName, e.Name()), info.Mode().Perm()))
			}
		}
	}
	// bin/*：必须可执行且可读
	metas, err := Scan(src)
	if err != nil {
		return append(errs, err.Error())
	}
	for _, m := range metas {
		binDir := filepath.Join(src, m.Dir, BinDir)
		entries, err := os.ReadDir(binDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			perm := info.Mode().Perm()
			if perm&0o100 == 0 || perm&0o004 == 0 {
				errs = append(errs, fmt.Sprintf("%s 权限 %o 不可执行或不可读（应为 0755）",
					filepath.Join(m.Dir, BinDir, e.Name()), perm))
			}
		}
	}
	return errs
}
