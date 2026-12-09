// Package dockerfile parses Dockerfiles and checks their COPY/ADD sources
// and ARG/ENV surface against the build arguments a pipeline passes.
package dockerfile

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// SourceFinding reports one missing COPY/ADD source.
type SourceFinding struct {
	Stage    string
	Source   string
	Resolved string
	// Reason replaces the default "COPY source not found" message when set.
	Reason string
}

// Describe renders a finding for CLI output.
func (f SourceFinding) Describe() string {
	if f.Reason != "" {
		return f.Reason
	}
	if f.Resolved == "" {
		return fmt.Sprintf("COPY source not found: %s", f.Source)
	}
	return fmt.Sprintf("COPY source not found: %s (resolved: %s)", f.Source, f.Resolved)
}

// CheckSources verifies that every literal COPY/ADD source of the given
// Dockerfiles exists on disk. Targets come from spec.checks, never from argv,
// so stage command formatting cannot break the check.
//
// Sources containing shell variables are skipped: they are expanded at build
// time and cannot be checked statically.
func CheckSources(targets []Target, bundleDir, buildpacksDir string) []SourceFinding {
	var out []SourceFinding
	for _, t := range targets {
		vars := dockerfileVars(t.Dockerfile, t.Args)
		stages := stageNames(t.Dockerfile)
		for _, src := range copySources(t.Dockerfile) {
			src.path = expandVars(src.path, vars)
			if ctx, ok := t.Contexts[src.from]; ok && StagingPath(ctx) {
				// The pipeline generates this context, so nothing is on disk yet.
				continue
			}
			if src.from != "" {
				if reason := unknownFrom(src.from, stages, t.Contexts); reason != "" {
					out = append(out, SourceFinding{Stage: t.Name, Reason: reason})
					continue
				}
			}
			resolved, ok := resolveSource(src, t.Context, t.Contexts, bundleDir, buildpacksDir)
			if !ok {
				continue
			}
			if !fsutil.Exists(resolved) {
				out = append(out, SourceFinding{Stage: t.Name, Source: src.path, Resolved: resolved})
			}
		}
	}
	return out
}

// StagingPath reports whether a path belongs to an area the pipeline produces
// itself (for example <project>/.build/buildpacks). Such paths cannot exist
// before the pipeline runs, so existence checks skip them.
//
// Staging areas are dot-directories; a typo in a repository path has no dot
// component and is still reported.
func StagingPath(dir string) bool {
	for part := range strings.SplitSeq(filepath.Clean(dir), string(filepath.Separator)) {
		if part != "." && part != ".." && strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

// Target is one Dockerfile plus the contexts and variables its COPY
// sources use.
type Target struct {
	Name       string
	Dockerfile string
	Context    string
	Contexts   map[string]string
	// Args are the build args (same meaning as --build-arg) used to expand
	// variables in COPY sources.
	Args map[string]string
}

// dockerfileVars collects ARG/ENV defaults from the Dockerfile, then overlays
// explicitly configured build args. Later values win, mirroring Docker.
//
// Only static values are collected: a value that references another variable is
// resolved at build time, so substituting it here would be wrong.
func dockerfileVars(dockerfile string, args map[string]string) map[string]string {
	vars := map[string]string{}
	if df, err := ParseArgs(dockerfile); err == nil {
		for name, decl := range df.Args {
			if decl.HasDefault {
				vars[name] = decl.Default
			}
		}
		for name, env := range df.Envs {
			if !strings.Contains(env.Value, "$") {
				vars[name] = env.Value
			}
		}
	}
	maps.Copy(vars, args)
	return vars
}

// unknownFrom reports a --from value that is neither a named context, a stage
// in this Dockerfile, nor an image reference.
//
// A bare identifier that matches no stage is almost always a typo: Docker would
// silently treat it as an image name and fail at build time.
func unknownFrom(from string, stages []string, contexts map[string]string) string {
	if _, ok := contexts[from]; ok {
		return ""
	}
	for _, name := range stages {
		if strings.EqualFold(name, from) {
			return ""
		}
	}
	if from == "bundle" || from == "buildpacks" {
		return ""
	}
	if strings.ContainsAny(from, "/:@.") || isNumeric(from) {
		return "" // image reference or stage index
	}
	return fmt.Sprintf("COPY --from=%s matches no stage in this Dockerfile", from)
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// expandVars substitutes ${NAME} and $NAME using known values. Unknown
// variables are left untouched so resolveSource can skip the source.
func expandVars(s string, vars map[string]string) string {
	for name, value := range vars {
		s = strings.ReplaceAll(s, dockerfileVar(name), value)
		s = strings.ReplaceAll(s, "$"+name, value)
	}
	return s
}

// stageNames returns the named build stages in declaration order.
// FROM lines may carry --platform=... before the image.
func stageNames(dockerfile string) []string {
	data, err := os.ReadFile(dockerfile)
	if err != nil {
		return nil
	}
	var names []string
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 4 || !strings.EqualFold(fields[0], "FROM") {
			continue
		}
		// FROM [--platform=x] image [AS name]
		for i := 2; i < len(fields)-1; i++ {
			if strings.EqualFold(fields[i], "AS") {
				names = append(names, fields[i+1])
				break
			}
		}
	}
	return names
}

// copySource is one COPY/ADD source with its optional --from value.
type copySource struct {
	from string
	path string
}

// copySources parses COPY and ADD instructions from a Dockerfile.
func copySources(dockerfile string) []copySource {
	data, err := os.ReadFile(dockerfile)
	if err != nil {
		return nil
	}
	var out []copySource
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 {
			continue
		}
		if !strings.EqualFold(fields[0], "COPY") && !strings.EqualFold(fields[0], "ADD") {
			continue
		}
		var from string
		var paths []string
		for _, f := range fields[1:] {
			switch {
			case strings.HasPrefix(f, "--from="):
				from = strings.TrimPrefix(f, "--from=")
			case strings.HasPrefix(f, "--"):
				// other flags (--chown, --chmod) carry no path
			default:
				paths = append(paths, f)
			}
		}
		if len(paths) < 2 {
			continue
		}
		for _, path := range paths[:len(paths)-1] {
			out = append(out, copySource{from: from, path: path})
		}
	}
	return out
}

// resolveSource maps a COPY source to an absolute path.
//
// The second return value is false when the source cannot be resolved
// statically (variables, multi-stage images, missing context).
func resolveSource(src copySource, contextDir string, contexts map[string]string, bundleDir, buildpacksDir string) (string, bool) {
	if strings.Contains(src.path, "$") {
		return "", false
	}
	if ctx, ok := contexts[src.from]; ok {
		return filepath.Join(ctx, src.path), true
	}
	switch src.from {
	case "":
		return filepath.Join(contextDir, src.path), true
	case "bundle":
		return filepath.Join(bundleDir, src.path), true
	case "buildpacks":
		return filepath.Join(buildpacksDir, src.path), true
	default:
		return "", false // named stage or image: resolved by the builder
	}
}
