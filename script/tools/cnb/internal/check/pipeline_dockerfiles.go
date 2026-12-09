package check

import (
	"os"
	"path/filepath"

	"learn-cnb-paketo/tools/cnb/internal/checks"
	"learn-cnb-paketo/tools/cnb/internal/plan"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specprofile "learn-cnb-paketo/tools/cnb/internal/spec/profile"
)

// checkPipelineDockerfiles verifies that every COPY/ADD source of the
// Dockerfiles a pipeline builds actually exists.
//
// The check was implemented in internal/checks but never wired to any caller,
// so a pipeline could reference a bundle path that does not exist and still
// pass `cnb check`. It is wired here, in the pipeline scope, because the
// Dockerfile targets come from the pipeline config (spec.checks.dockerfiles).
func (r *Report) checkPipelineDockerfiles(projectDir, pipelinePath, repo string) {
	path := pipelinePath
	if path == "" {
		path = pipelineFileOf(projectDir)
	}
	f := readPipelineFile(path)
	if f == nil || len(f.Spec.Checks.Dockerfiles) == 0 {
		return
	}
	bundleDir := bundleDirOf(f, projectDir)
	buildpacksDir := buildpacksDirOf(repo)
	targets, err := pipelineDockerfileTargets(f, projectDir, repo, bundleDir)
	if err != nil {
		r.add(ScopePipeline, path, err.Error())
		return
	}
	for _, finding := range checks.CheckDockerfiles(targets, bundleDir, buildpacksDir) {
		r.add(ScopePipeline, finding.Stage, finding.Describe())
	}
}

// pipelineDockerfileTargets resolves spec.checks.dockerfiles into the target
// shape the checker expects. The placeholder table is the same one stages
// use, so ${bundle} / ${repo} mean exactly what they mean in run.
func pipelineDockerfileTargets(f *specprofile.File, projectDir, repo, bundleDir string) ([]checks.DockerfileTarget, error) {
	if len(f.Spec.Checks.Dockerfiles) == 0 {
		return nil, nil
	}
	manifestPath := manifestPathOf(f, projectDir)
	lock, err := manifest.Load(manifestPath)
	if err != nil {
		return nil, err
	}
	opts := plan.Options{
		Project:   projectDir,
		Materials: filepath.Dir(manifestPath),
		// Repo is the workspace root: ${runtime.repo} in a pipeline config
		// resolves against it, so contexts like
		// "${runtime.repo}/buildpacks/paketo" must not be joined onto the
		// project directory.
		Repo:   repo,
		Bundle: bundleDir,
	}
	p, _, err := plan.Build(f, lock, opts)
	if err != nil {
		return nil, err
	}
	out := make([]checks.DockerfileTarget, 0, len(p.Dockerfiles))
	for _, t := range p.Dockerfiles {
		out = append(out, checks.DockerfileTarget{
			Name:       t.Name,
			Dockerfile: t.Dockerfile,
			Context:    t.Context,
			Contexts:   t.Contexts,
			Args:       t.Args,
		})
	}
	return out, nil
}

// manifestPathOf resolves the material manifest a project points at.
func manifestPathOf(f *specprofile.File, projectDir string) string {
	manifest := f.Spec.Project.Assets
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
func bundleDirOf(f *specprofile.File, projectDir string) string {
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
func readPipelineFile(path string) *specprofile.File {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	f, _, err := specprofile.Parse(data)
	if err != nil {
		return nil
	}
	return f
}
