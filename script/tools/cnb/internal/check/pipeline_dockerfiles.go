package check

import (
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/dockerfile"
	"learn-cnb-paketo/tools/cnb/internal/plan"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

// checkPipelineDockerfiles verifies the pipeline against the Dockerfiles it
// builds, for every target:
//
//   - the plan builds, which enforces the build_args/ARG/ENV rules of
//     PRT-004 sections 5.1.2 and 5.1.3;
//   - every literal COPY/ADD source of those Dockerfiles exists;
//   - every declared path (context/contexts, script, shell requires) exists.
//
// Both checks were implemented but never wired to a caller, so a pipeline could
// reference a bundle path that does not exist, pass a build arg no Dockerfile
// declares, or omit one it requires, and still pass `cnb check`.
//
// Paths are resolved by the plan package so this check sees exactly what
// `pipeline run` would execute; resolving them here duplicated the placeholder
// table and looked paths up relative to the process working directory.
func (r *Report) checkPipelineDockerfiles(projectDir, pipelinePath, repo string) {
	path := pipelinePath
	if path == "" {
		path = pipelineFileOf(projectDir)
	}
	f := readPipelineFile(path)
	if f == nil {
		return
	}
	// Protocol-level validation errors are reported by checkPipeline; do not
	// repeat them here.
	if len(f.Validate()) > 0 {
		return
	}
	manifestPath := manifestPathOf(f, projectDir)
	lock, err := manifest.Load(manifestPath)
	if err != nil {
		r.add(ScopePipeline, manifestPath, err.Error())
		return
	}
	bundleDir := bundleDirOf(f, projectDir)
	opts := plan.Options{
		ConfigDir: projectDir,
		Materials: filepath.Dir(manifestPath),
		Repo:      repo,
		Bundle:    bundleDir,
		// check 是静态校验入口：在这里 stat 配置声明的路径
		// （context/contexts、script、shell requires），plan 本身保持离线可用。
		ValidatePaths: true,
	}
	built, err := plan.Build(f, lock, opts)
	if err != nil {
		r.add(ScopePipeline, path, err.Error())
		return
	}
	r.checkPipelineInputs(path, built)
	targets, err := plan.DockerfileTargets(f, lock, opts)
	if err != nil {
		r.add(ScopePipeline, path, err.Error())
		return
	}
	buildpacksDir := buildpacksDirOf(repo)
	for _, target := range targets {
		for _, finding := range dockerfile.CheckSources([]dockerfile.Target{target}, bundleDir, buildpacksDir) {
			r.add(ScopePipeline, finding.Stage, finding.Describe())
		}
	}
}

// checkPipelineInputs 报告输入产物（[[images.inputs]]）的状态：
//   - 文件缺失 → warning：上游产物未就绪，会阻塞引用它的阶段
//   - 校验和不符 → error：内容对不上
//   - 没有 .sha256 → warning：跳过校验
//
// 缺失只是提示，不阻塞 check：上游项目还没跑是正常状态。
func (r *Report) checkPipelineInputs(pipelinePath string, built *plan.Plan) {
	// input id → 引用它的阶段名
	blocked := map[string][]string{}
	paths := map[string]string{}
	for _, st := range built.Stages {
		for id, path := range st.InputPaths {
			paths[id] = path
			blocked[id] = append(blocked[id], st.Name)
		}
	}
	for _, issue := range plan.CheckInputs(paths) {
		switch issue.Kind {
		case plan.InputMissing:
			r.addLevel(ScopePipeline, pipelinePath, LevelWarning,
				"inputs."+issue.ID+": artifact not ready; blocks stage "+strings.Join(blocked[issue.ID], ", ")+": "+issue.Message())
		case plan.InputChecksum:
			r.add(ScopePipeline, pipelinePath, issue.Message())
		default:
			r.addLevel(ScopePipeline, pipelinePath, LevelWarning, "inputs."+issue.ID+": "+issue.Message())
		}
	}
}

// manifestPathOf resolves the material manifest a project points at.
func manifestPathOf(f *specpipeline.Config, projectDir string) string {
	manifest := f.Materials.Manifest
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
func bundleDirOf(f *specpipeline.Config, projectDir string) string {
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
func readPipelineFile(path string) *specpipeline.Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	f, err := specpipeline.Parse(data)
	if err != nil {
		return nil
	}
	return f
}
