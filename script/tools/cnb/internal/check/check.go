// Package check 执行项目级静态校验。
package check

import (
	"os"
	"path/filepath"
	"sort"

	"learn-cnb-paketo/tools/cnb/internal/buildconfig"
	"learn-cnb-paketo/tools/cnb/internal/buildpack"
	"learn-cnb-paketo/tools/cnb/internal/buildvars"
	"learn-cnb-paketo/tools/cnb/internal/project"
	specbuildconfig "learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
	specbuildpack "learn-cnb-paketo/tools/cnb/internal/spec/buildpack"
	specbuildvars "learn-cnb-paketo/tools/cnb/internal/spec/buildvars"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

const (
	// LevelError 表示错误。
	LevelError = "error"
	// LevelWarning 表示警告。
	LevelWarning = "warning"
)

// Finding 是一条检查结果。
type Finding struct {
	Scope   string `json:"scope"`
	Path    string `json:"path,omitempty"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Report 是一个项目的检查结果。
type Report struct {
	Project  string    `json:"project"`
	Scopes   []string  `json:"scopes"`
	Findings []Finding `json:"findings"`
}

// Options 控制检查范围。
type Options struct {
	Project   string
	Repo      string
	Scopes    []string
	Assets    string
	Pipeline  string
	BuildVars string
	Strict    bool
}

var allScopes = []string{ScopeLayout, ScopeImages, ScopePipeline, ScopeBuildpack, ScopeConfig, ScopeMaterials}

// Scopes 返回全部 scope。
func Scopes() []string { return append([]string{}, allScopes...) }

// Run 执行一个项目的检查。
func Run(o Options) Report {
	// 项目根与仓库根先绝对化：占位符（${runtime.project} / ${runtime.repo}）
	// 与相对路径解析都依赖它们，相对路径会让同一份配置随工作目录变化。
	o.Project = absOrSelf(o.Project)
	o.Repo = absOrSelf(o.Repo)
	r := Report{Project: o.Project, Findings: []Finding{}, Scopes: []string{}}
	selected := map[string]bool{}
	if len(o.Scopes) == 0 {
		for _, s := range allScopes {
			selected[s] = true
			r.Scopes = append(r.Scopes, s)
		}
	} else {
		for _, s := range o.Scopes {
			selected[s] = true
			r.Scopes = append(r.Scopes, s)
		}
	}
	if selected[ScopeLayout] || selected[ScopeImages] {
		pr := project.Check(o.Project)
		if selected[ScopeLayout] {
			r.addProjectErrors(ScopeLayout, pr.Errors)
		}
		if selected[ScopeImages] {
			r.addProjectErrors(ScopeImages, pr.Errors)
		}
	}
	if selected[ScopePipeline] {
		r.checkPipeline(o.Pipeline)
		r.checkPipelineDockerfiles(o.Project, o.Pipeline, o.Repo)
	}
	if selected[ScopeBuildpack] {
		r.checkBuildpack(o.Repo, o.Project)
	}
	if selected[ScopeConfig] {
		r.checkConfig(o.Repo, o.Project, o.Strict, o.BuildVars)
	}
	if selected[ScopeMaterials] {
		r.checkMaterials(o.Repo, o.Assets)
	}
	return r
}

func (r *Report) addProjectErrors(scope string, errs []string) {
	for _, e := range errs {
		r.Findings = append(r.Findings, Finding{Scope: scope, Level: LevelError, Message: e})
	}
}

func (r *Report) checkPipeline(path string) {
	if path == "" {
		path = filepath.Join(r.Project, pipelineFile)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		r.add(ScopePipeline, path, err.Error())
		return
	}
	f, warns, err := specpipeline.Parse(data)
	if err != nil {
		r.add(ScopePipeline, path, err.Error())
		return
	}
	for _, w := range warns {
		r.addLevel(ScopePipeline, path, LevelWarning, w.String())
	}
	for _, e := range f.Validate() {
		r.add(ScopePipeline, path, e.Error())
	}
}

func (r *Report) checkBuildpack(repo, projectDir string) {
	metas, err := buildpack.Scan(filepath.Join(repo, buildpacksDir, paketoDir))
	if err != nil {
		r.add(ScopeBuildpack, "", err.Error())
		return
	}
	order := filepath.Join(projectDir, dockerDir, commonDir, orderFile)
	entries, err := specbuildpack.ReadOrder(order)
	if err != nil {
		r.add(ScopeBuildpack, order, err.Error())
		return
	}
	dockerfile := filepath.Join(projectDir, dockerDir, variantsDir, debianDir, builderFile)
	for _, e := range buildpack.Check(metas, entries, dockerfile) {
		r.add(ScopeBuildpack, "", e)
	}
	for _, e := range buildpack.ValidateFileModes(filepath.Join(repo, buildpacksDir, paketoDir)) {
		r.add(ScopeBuildpack, "", e)
	}
}

func (r *Report) checkConfig(repo, projectDir string, strict bool, buildVars string) {
	path := buildVars
	if path == "" {
		path = buildconfig.Path(repo)
	}
	f, err := specbuildconfig.Read(path)
	if err != nil {
		r.add(ScopeConfig, path, err.Error())
		return
	}
	for _, e := range buildconfig.Check(f) {
		r.add(ScopeConfig, path, e)
	}
	r.checkEnvFiles(projectDir, f, strict)

	varsPath := filepath.Join(repo, "buildpacks", "paketo", "variables.toml")
	vf, err := specbuildvars.Read(varsPath)
	if err != nil {
		r.add(ScopeConfig, varsPath, err.Error())
		return
	}
	for _, e := range buildvars.Check(repo, vf) {
		r.add(ScopeConfig, varsPath, e)
	}
}

func (r *Report) checkEnvFiles(projectDir string, f *specbuildconfig.Config, strict bool) {
	byName := map[string]specbuildconfig.Var{}
	for _, v := range f.Var {
		byName[v.Name] = v
	}
	for _, name := range []string{"build.env", "override.env"} {
		path := filepath.Join(projectDir, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}
		env, errs := buildconfig.EnvFile(path)
		if len(errs) > 0 {
			for _, e := range errs {
				r.add(ScopeConfig, path, e)
			}
			continue
		}
		for _, e := range buildconfig.CheckValues(f, env, strict) {
			r.add(ScopeConfig, path, e)
		}
		if name != "build.env" {
			continue
		}
		for key := range env {
			if v, ok := byName[key]; ok && v.Kind == "runtime-version" {
				r.add(ScopeConfig, path, key+" must not be set in build.env")
			}
		}
	}
}

func (r *Report) checkMaterials(repo, assets string) {
	path := assets
	if path == "" {
		path = filepath.Join(repo, projectDir, assetsFile)
	}
	f, err := manifest.Load(path)
	if err != nil {
		r.add(ScopeMaterials, path, err.Error())
		return
	}
	for _, e := range f.Validate() {
		r.add(ScopeMaterials, path, e.Error())
	}
}

// absOrSelf resolves p to an absolute path, returning it unchanged on error.
func absOrSelf(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func (r *Report) add(scope, path, msg string) { r.addLevel(scope, path, "error", msg) }

func (r *Report) addLevel(scope, path, level, msg string) {
	r.Findings = append(r.Findings, Finding{Scope: scope, Path: path, Level: level, Message: msg})
}

// HasError 返回是否存在 error。
func (r Report) HasError(strict bool) bool {
	for _, f := range r.Findings {
		if f.Level == LevelError || (strict && f.Level == LevelWarning) {
			return true
		}
	}
	return false
}

// Sort 按 scope/path/message 稳定排序。
func (r *Report) Sort() {
	sort.Slice(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		if a.Scope != b.Scope {
			return a.Scope < b.Scope
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Message < b.Message
	})
}
