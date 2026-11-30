package buildpack

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	specbuildpack "learn-cnb-paketo/tools/cnb/internal/spec/buildpack"
)

var semver = regexp.MustCompile(`\b\d+\.\d+\.\d+\b`)

// Check 校验 order 与 Dockerfile 是否仍引用 buildpack.toml 的版本。
func Check(metas []Meta, order []specbuildpack.OrderEntry, dockerfile string) []string {
	known := map[string]string{}
	for _, m := range metas {
		known[m.ID] = m.Version
	}
	var errs []string
	for _, o := range order {
		v, ok := known[o.ID]
		if !ok {
			// order 可以引用 assets 提供的 buildpack（如 procfile）。
			continue
		}
		if o.Version != v {
			errs = append(errs, fmt.Sprintf("order %s version %s != buildpack.toml %s", o.ID, o.Version, v))
		}
	}
	data, err := os.ReadFile(dockerfile)
	if err != nil {
		return append(errs, err.Error())
	}
	if !strings.Contains(string(data), "COPY --from=buildpacks / /cnb/buildpacks/") {
		errs = append(errs, "dockerfile must copy the generated buildpacks layout")
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "/cnb/buildpacks/") && semver.MatchString(line) {
			errs = append(errs, fmt.Sprintf("dockerfile:%d has a hardcoded buildpack version", i+1))
		}
	}
	return errs
}
