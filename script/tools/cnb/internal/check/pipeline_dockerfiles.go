package check

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/checks"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

// checkPipelineDockerfiles verifies that every COPY/ADD source of the
// Dockerfiles a pipeline builds actually exists.
//
// The check was implemented in internal/checks but never wired to any caller,
// so a pipeline could reference a bundle path that does not exist and still
// pass `cnb check`. It is wired here, in the pipeline scope, because the
// Dockerfile targets come from the pipeline config.
func (r *Report) checkPipelineDockerfiles(projectDir, pipelinePath, repo string) {
	path := pipelinePath
	if path == "" {
		path = pipelineFileOf(projectDir)
	}
	f := readPipelineFile(path)
	if f == nil {
		return
	}
	bundleDir := bundleDirOf(f, projectDir)
	buildpacksDir := buildpacksDirOf(repo)
	for _, target := range f.Project.Targets {
		for _, t := range pipelineDockerfileTargets(f, target) {
			for _, finding := range checks.CheckDockerfiles([]checks.DockerfileTarget{t}, bundleDir, buildpacksDir) {
				r.add(ScopePipeline, finding.Stage, finding.Describe())
			}
		}
	}
}

// pipelineDockerfileTargets resolves the image stages of a pipeline into the
// target shape the checker expects.
//
// The placeholder table is the same one stages use, so ${bundle} / ${repo} mean
// exactly what they mean in run. The values are resolved per target because
// the Dockerfile path and build args may depend on the variant.
func pipelineDockerfileTargets(f *specpipeline.File, target specpipeline.Target) []checks.DockerfileTarget {
	out := make([]checks.DockerfileTarget, 0, len(f.Stages))
	for _, st := range f.Stages {
		if st.Kind != specpipeline.KindImage {
			continue
		}
		dockerfile := expandTargetValue(st.ImageSpec.Dockerfile, target)
		context := st.ImageSpec.Context
		if context == "" {
			context = "."
		}
		contexts := make(map[string]string, len(st.ImageSpec.Contexts))
		for name, value := range st.ImageSpec.Contexts {
			contexts[name] = expandTargetValue(value, target)
		}
		args := make(map[string]string, len(st.ImageSpec.BuildArgs))
		for name, value := range st.ImageSpec.BuildArgs {
			args[name] = expandTargetValue(value, target)
		}
		for variant, va := range st.ImageSpec.Variants {
			if variant != target.Variant {
				continue
			}
			for name, value := range va.BuildArgs {
				args[name] = expandTargetValue(value, target)
			}
		}
		out = append(out, checks.DockerfileTarget{
			Name:       st.ImageSpec.Dockerfile,
			Dockerfile: dockerfile,
			Context:    context,
			Contexts:   contexts,
			Args:       args,
		})
	}
	return out
}

// expandTargetValue expands the target-scoped placeholders used in Dockerfile
// paths and build args. Values that need the full placeholder table (bundle,
// repo) are resolved by the plan package; here only the target ones are, since
// the checker resolves contexts itself.
func expandTargetValue(s string, target specpipeline.Target) string {
	if !strings.Contains(s, "${") {
		return s
	}
	r := strings.NewReplacer(
		"${target.id}", target.ID,
		"${target.platform}", target.Platform,
		"${target.arch}", archOf(target.Platform),
		"${target.variant}", target.Variant,
		"${target.libc}", target.Libc,
		"${target.container_platform}", strings.Replace(target.Platform, "-", "/", 1),
	)
	return r.Replace(s)
}

// archOf returns the architecture part of a platform name.
func archOf(platform string) string {
	if i := strings.Index(platform, "-"); i >= 0 {
		return platform[i+1:]
	}
	return platform
}

// manifestPathOf resolves the material manifest a project points at.
func manifestPathOf(f *specpipeline.File, projectDir string) string {
	manifest := f.Project.Assets
	if manifest == "" {
		manifest = assetsFile
	}
	if filepath.IsAbs(manifest) {
		return manifest
	}
	return filepath.Join(projectDir, manifest)
}

// bundleDirOf resolves the bundle directory for a project: the manifest's
// [bundle].path when readable, otherwise the default name next to it.
func bundleDirOf(f *specpipeline.File, projectDir string) string {
	manifestPath := manifestPathOf(f, projectDir)
	lock, err := manifest.Load(manifestPath)
	if err != nil {
		return filepath.Join(filepath.Dir(manifestPath), manifest.DefaultBundle)
	}
	return lock.BundleDir(filepath.Dir(manifestPath))
}

// buildpacksDirOf points at the shared buildpack sources.
func buildpacksDirOf(repo string) string {
	return filepath.Join(repo, buildpacksDir, paketoDir)
}

// pipelineFileOf returns the pipeline config path of a project.
func pipelineFileOf(projectDir string) string {
	return filepath.Join(projectDir, pipelineFile)
}

// readPipelineFile parses a pipeline config, returning nil when it cannot be
// read (the caller reports that separately).
func readPipelineFile(path string) *specpipeline.File {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	f, _, err := specpipeline.Parse(data)
	if err != nil {
		return nil
	}
	return f
}

// stageNames returns the stage names of a pipeline (error messages).
func stageNames(f *specpipeline.File) []string {
	out := make([]string, 0, len(f.Stages))
	for _, st := range f.Stages {
		out = append(out, st.Name)
	}
	return out
}

// sortedKeys returns the sorted keys of a string map.
func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
