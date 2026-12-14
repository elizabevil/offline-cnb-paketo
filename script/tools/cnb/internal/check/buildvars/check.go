// Package buildvars 校验 buildpacks/paketo/variables.toml。
package buildvars

import (
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"path/filepath"
	"regexp"

	"learn-cnb-paketo/tools/cnb/internal/spec/buildvars"
)

var nameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// Check 校验登记表本身以及 defined_in 引用。
func Check(repo string, f *buildvars.Config) []string {
	var errs []string
	seen := map[string]bool{}
	for _, v := range f.Variable {
		if !nameRe.MatchString(v.Name) {
			errs = append(errs, "invalid name: "+v.Name)
		}
		if seen[v.Name] {
			errs = append(errs, "duplicate name: "+v.Name)
		}
		seen[v.Name] = true
		if v.Buildpack == "" {
			errs = append(errs, v.Name+": buildpack required")
		}
		if v.DefinedIn == "" {
			errs = append(errs, v.Name+": defined_in required")
			continue
		}
		path := filepath.Join(repo, "buildpacks", "paketo", v.DefinedIn)
		if !fsutil.Exists(path) {
			errs = append(errs, v.Name+": defined_in not found: "+v.DefinedIn)
		}
	}
	return errs
}
