// Package plan 把 v2 流水线配置展开为可执行的阶段计划（绝对路径 + 最终 argv）。
package plan

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"learn-cnb-paketo/tools/cnb/internal/checks"
	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// DefaultTimeout 是未声明 timeout 时的默认值。
const DefaultTimeout = 10 * time.Minute

// Stage is one resolved step.
type Stage struct {
	// Name 是阶段名。
	Name string
	// Target 是该阶段所属的 target id；per_target = false 时为空。
	Target string
	// Description is informational only.
	Description string
	// Argv 是最终命令。
	Argv []string
	// Workdir 是工作目录（绝对）。
	Workdir string
	// Env 是附加环境变量。
	Env []string
	// Timeout 是执行超时。
	Timeout time.Duration
	// ContinueOnError 表示失败后继续。
	ContinueOnError bool
}

// Plan is a full execution plan.
type Plan struct {
	// Project 是项目名。
	Project string
	// Platform 是计划覆盖的平台；多 target 时为目标平台的集合。
	Platform string
	// Bundle 是物料目录（绝对）。
	Bundle string
	// Targets 是本计划覆盖的 target id。
	Targets []string
	// Stages 是按依赖拓扑排序的阶段。
	Stages []Stage
}

// Options are the resolved roots a plan is built from.
type Options struct {
	// ConfigDir is the directory holding the pipeline config (absolute).
	//
	// 配置里的相对路径（dockerfile / context / contexts / workdir / script）
	// 都以它为锚点：观察者读的是 pipeline 文件，路径就从该文件所在目录起算。
	ConfigDir string
	// Materials is the directory holding the manifest (absolute).
	Materials string
	// Repo is the workspace root (absolute).
	Repo string
	// Bundle is the material directory (absolute).
	Bundle string
	// Target selects a single target by id; empty means all targets.
	Target string
	// ValidatePaths makes Build stat the paths the pipeline declares
	// (context/contexts, script, shell requires).
	//
	// It is opt-in: plan must work before materials are staged, so
	// `pipeline plan/run` leave it false and `cnb check --scope pipeline`
	// turns it on.
	ValidatePaths bool
}

// Placeholders returns the supported variables and their resolved values for
// one target. With no target selected the first target is used.
func Placeholders(f *pipeline.Config, lock *manifest.Manifest, opts Options) ([]Placeholder, error) {
	opts, err := opts.normalize()
	if err != nil {
		return nil, err
	}
	targets, err := selectTargets(f, opts.Target)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, &errs.Missing{What: "project.targets"}
	}
	v, err := newVars(f, lock, opts, targets[0])
	if err != nil {
		return nil, err
	}
	return v.Table(), nil
}

// normalize 把相对根解析成绝对路径，保证同一份配置在任何工作目录下等价。
func (o Options) normalize() (Options, error) {
	for _, p := range []*string{&o.ConfigDir, &o.Materials, &o.Repo, &o.Bundle} {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return Options{}, errs.Wrap("resolve "+*p, err)
		}
		*p = abs
	}
	return o, nil
}

// Build 展开占位符、绝对化路径，按依赖拓扑排序生成执行计划。
func Build(f *pipeline.Config, lock *manifest.Manifest, opts Options) (*Plan, []errs.Warning, error) {
	if errsOut := f.Validate(); len(errsOut) > 0 {
		return nil, nil, errsOut[0]
	}
	opts, err := opts.normalize()
	if err != nil {
		return nil, nil, err
	}
	targets, err := selectTargets(f, opts.Target)
	if err != nil {
		return nil, nil, err
	}
	p := &Plan{Project: f.Metadata.Name, Bundle: opts.Bundle}
	for _, t := range targets {
		p.Targets = append(p.Targets, t.ID)
	}
	// 全局阶段（per_target = false）只展开一次，放在所有 target 之前。
	global, err := expandGlobal(f, lock, opts)
	if err != nil {
		return nil, nil, err
	}
	p.Stages = append(p.Stages, global...)
	for _, t := range targets {
		stages, err := expandTarget(f, lock, opts, t)
		if err != nil {
			return nil, nil, err
		}
		p.Stages = append(p.Stages, stages...)
	}
	if err := checkStageNames(p.Stages); err != nil {
		return nil, nil, err
	}
	return p, nil, nil
}

// checkStageNames 保证展开后的阶段名唯一。
//
// 名字是 --from/--until 的定位键；自动生成的 <name>.save 阶段与用户阶段共用
// 同一个命名空间，撞名会让截断调试命中错误的那条，执行顺序也变得不可预期。
func checkStageNames(stages []Stage) error {
	seen := map[string]bool{}
	for _, st := range stages {
		if seen[st.Name] {
			return &errs.Invalid{
				Field:  "stages.name",
				Value:  st.Name,
				Reason: "duplicate expanded stage name (generated <name>.save stages share the same namespace)",
			}
		}
		seen[st.Name] = true
	}
	return nil
}

// expandGlobal expands the stages that run once for the whole pipeline.
func expandGlobal(f *pipeline.Config, lock *manifest.Manifest, opts Options) ([]Stage, error) {
	ordered, err := topoSort(f.Stages.All())
	if err != nil {
		return nil, err
	}
	var out []Stage
	for _, st := range ordered {
		if !isGlobal(st) {
			continue
		}
		// 全局阶段不绑定 target；用第一个 target 展开占位符（平台相关值取它）。
		if len(f.Project.Targets) == 0 {
			continue
		}
		vars, err := newVars(f, lock, opts, f.Project.Targets[0])
		if err != nil {
			return nil, err
		}
		expanded, err := expandStage(st, vars, opts.ConfigDir, "")
		if err != nil {
			return nil, err
		}
		out = append(out, expanded)
	}
	return out, nil
}

// isGlobal reports whether the stage runs once for the whole pipeline.
//
// per_target defaults to true, so only an explicit false makes a stage global.
func isGlobal(st pipeline.Stage) bool {
	c := st.Common()
	return c.PerTarget != nil && !*c.PerTarget
}

// selectTargets picks the targets a plan covers. An empty id means all.
func selectTargets(f *pipeline.Config, only string) ([]pipeline.Target, error) {
	if only == "" {
		return f.Project.Targets, nil
	}
	t, ok := f.FindTarget(only)
	if !ok {
		return nil, &errs.NotFound{Kind: "target", Ref: only, Known: targetIDs(f)}
	}
	return []pipeline.Target{*t}, nil
}

// expandTarget expands every stage for one target, in topological order.
func expandTarget(f *pipeline.Config, lock *manifest.Manifest, opts Options, t pipeline.Target) ([]Stage, error) {
	vars, err := newVars(f, lock, opts, t)
	if err != nil {
		return nil, err
	}
	ordered, err := topoSort(f.Stages.All())
	if err != nil {
		return nil, err
	}
	out := make([]Stage, 0, len(ordered))
	for _, st := range ordered {
		if isGlobal(st) {
			// Global stage: expanded once by expandGlobal.
			continue
		}
		expanded, err := expandStage(st, vars, opts.ConfigDir, t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, expanded)
		if img, ok := st.(pipeline.ImageStage); ok {
			if archive, ok, err := archiveStage(vars, img, t.ID, opts.ConfigDir); err != nil {
				return nil, err
			} else if ok {
				out = append(out, archive)
			}
		}
	}
	return out, nil
}

// topoSort orders stages so every stage comes after its needs.
func topoSort(stages []pipeline.Stage) ([]pipeline.Stage, error) {
	byName := map[string]pipeline.Stage{}
	for _, st := range stages {
		byName[st.Common().Name] = st
	}
	indeg := map[string]int{}
	dependents := map[string][]string{}
	for _, st := range stages {
		indeg[st.Common().Name] = 0
	}
	for _, st := range stages {
		c := st.Common()
		for _, n := range c.Needs {
			if _, ok := byName[n]; !ok {
				continue
			}
			indeg[c.Name]++
			dependents[n] = append(dependents[n], c.Name)
		}
	}
	ready := make([]string, 0, len(stages))
	for _, st := range stages {
		if name := st.Common().Name; indeg[name] == 0 {
			ready = append(ready, name)
		}
	}
	slices.Sort(ready)
	out := make([]pipeline.Stage, 0, len(stages))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]
		out = append(out, byName[name])
		deps := dependents[name]
		slices.Sort(deps)
		for _, d := range deps {
			indeg[d]--
			if indeg[d] == 0 {
				ready = insertSorted(ready, d)
			}
		}
	}
	if len(out) != len(stages) {
		return nil, &errs.Invalid{Field: "stages.needs", Value: "cycle", Reason: "dependency cycle detected"}
	}
	return out, nil
}

// insertSorted inserts a name into a sorted slice.
func insertSorted(list []string, name string) []string {
	i := slices.Index(list, name)
	if i < 0 {
		return append(list, name)
	}
	return list
}

// expandStage expands one stage into a runnable step.
func expandStage(st pipeline.Stage, vars vars, configDir, targetID string) (Stage, error) {
	c := st.Common()
	argv, err := expandAll(vars, st, configDir)
	if err != nil {
		return Stage{}, err
	}
	workdir, err := absPath(configDir, c.Workdir)
	if err != nil {
		return Stage{}, err
	}
	timeout := DefaultTimeout
	if c.Timeout != "" {
		if timeout, err = time.ParseDuration(c.Timeout); err != nil {
			return Stage{}, &errs.Invalid{Field: protocol.StageField(c.Name, "timeout"), Value: c.Timeout, Reason: "expect duration like 10m"}
		}
	}
	env := make([]string, 0, len(c.Env))
	for _, k := range slices.Sorted(maps.Keys(c.Env)) {
		value, err := vars.expand(c.Env[k])
		if err != nil {
			return Stage{}, &errs.Invalid{Field: protocol.StageField(c.Name, "env."+k), Value: c.Env[k], Reason: err.Error()}
		}
		env = append(env, k+"="+value)
	}
	// 同名 stage 在不同 target 下必须有可区分的名字：
	// --from / --until 按名字定位，否则无法只跑某个 target 的一段。
	name := protocol.StageName(c.Name, targetID)
	return Stage{
		Name: name, Target: targetID, Description: c.Description,
		Argv: argv, Workdir: workdir, Env: env,
		Timeout: timeout, ContinueOnError: c.ContinueOnError,
	}, nil
}

// expandAll builds the argv of a stage, by kind.
func expandAll(v vars, st pipeline.Stage, configDir string) ([]string, error) {
	c := st.Common()
	switch s := st.(type) {
	case pipeline.ImageStage:
		return expandImage(v, s, configDir)
	case pipeline.ScriptStage:
		args, err := expandList(v, s.Args, protocol.StageField(c.Name, "script.args"))
		if err != nil {
			return nil, err
		}
		script, err := expandPath(v, s.Script, configDir, protocol.StageField(c.Name, "script"))
		if err != nil {
			return nil, err
		}
		if v.validatePaths {
			if err := v.requirePath(protocol.StageField(c.Name, "script"), s.Script, script, false); err != nil {
				return nil, err
			}
		}
		return append([]string{"sh", script}, args...), nil
	case pipeline.CNBStage:
		args, err := expandList(v, s.Args, protocol.StageField(c.Name, "cnb.args"))
		if err != nil {
			return nil, err
		}
		tool, err := v.hostTool()
		if err != nil {
			return nil, err
		}
		return append([]string{tool, s.Command}, args...), nil
	case pipeline.ShellStage:
		argv, err := expandList(v, s.Run, protocol.StageField(c.Name, "shell.run"))
		if err != nil {
			return nil, err
		}
		if v.validatePaths {
			for i, raw := range s.Requires {
				field := protocol.StageListField(c.Name, "requires", i)
				abs, err := expandPath(v, raw, configDir, field)
				if err != nil {
					return nil, err
				}
				if err := v.requirePath(field, raw, abs, false); err != nil {
					return nil, err
				}
			}
		}
		return argv, nil
	}
	return nil, &errs.Invalid{Field: protocol.StageField(c.Name, "kind"), Value: string(st.Kind()), Reason: "unknown stage kind"}
}

// expandList expands each element of a list.
func expandList(v vars, list []string, field string) ([]string, error) {
	out := make([]string, 0, len(list))
	for i, item := range list {
		value, err := v.expand(item)
		if err != nil {
			return nil, &errs.Invalid{Field: fmt.Sprintf("%s[%d]", field, i), Value: item, Reason: err.Error()}
		}
		out = append(out, value)
	}
	return out, nil
}

// resolvedImage is one image stage with every placeholder expanded.
//
// 所有路径都是绝对路径：配置里的路径锚定 pipeline 配置文件所在目录，而 argv 会在 stage 的
// workdir 下执行，只有绝对化才能让"校验看的文件"和"构建用的文件"是同一个。
type resolvedImage struct {
	// File 是 Dockerfile 的绝对路径。
	File string
	// Context 是构建上下文的绝对路径。
	Context string
	// Contexts 是命名构建上下文的绝对路径。
	Contexts map[string]string
	// BuildArgs 是已展开的构建参数。
	BuildArgs map[string]string
}

// resolveImage expands the Dockerfile path, contexts and build args of an image
// stage for the current target.
func resolveImage(v vars, st pipeline.ImageStage, configDir string) (resolvedImage, error) {
	c := st.Common()
	buildArgs, err := v.buildArgs(st, c.Name)
	if err != nil {
		return resolvedImage{}, err
	}
	file, err := expandPath(v, st.Dockerfile, configDir, protocol.StageField(c.Name, "dockerfile"))
	if err != nil {
		return resolvedImage{}, err
	}
	context := configDir // 未声明 context 时默认配置目录（"."）
	if st.Context != "" {
		if context, err = expandPath(v, st.Context, configDir, protocol.StageField(c.Name, "context")); err != nil {
			return resolvedImage{}, err
		}
	}
	contexts := make(map[string]string, len(st.Contexts))
	for name, raw := range st.Contexts {
		value, err := expandPath(v, raw, configDir, protocol.StageField(c.Name, "contexts."+name))
		if err != nil {
			return resolvedImage{}, err
		}
		contexts[name] = value
	}
	return resolvedImage{File: file, Context: context, Contexts: contexts, BuildArgs: buildArgs}, nil
}

// expandPath 展开占位符并把路径绝对化（路径锚定 pipeline 配置文件所在目录）。
func expandPath(v vars, raw, configDir, field string) (string, error) {
	expanded, err := v.expand(raw)
	if err != nil {
		return "", &errs.Invalid{Field: field, Value: raw, Reason: err.Error()}
	}
	return absPath(configDir, expanded)
}

// expandImage builds the argv of an image stage and validates its build args
// against the Dockerfile (PRT-004 sections 5.1.2 and 5.1.3).
func expandImage(v vars, st pipeline.ImageStage, configDir string) ([]string, error) {
	c := st.Common()
	ri, err := resolveImage(v, st, configDir)
	if err != nil {
		return nil, err
	}
	if err := validateImageArgs(c.Name, v.rawBuildArgs(st), ri); err != nil {
		return nil, err
	}
	if v.validatePaths {
		if err := v.requirePath(protocol.StageField(c.Name, "context"), st.Context, ri.Context, true); err != nil {
			return nil, err
		}
		for _, name := range slices.Sorted(maps.Keys(ri.Contexts)) {
			if err := v.requirePath(protocol.StageField(c.Name, "contexts."+name), st.Contexts[name], ri.Contexts[name], true); err != nil {
				return nil, err
			}
		}
	}
	tool, err := v.hostTool()
	if err != nil {
		return nil, err
	}
	argv := []string{tool, "image", "build", "--cli", "auto"}
	argv = append(argv, "--file", ri.File)
	if st.Image != "" {
		// 镜像契约的引用就是镜像的 tag；${output.*} 被下游用作 BASE_IMAGE_TAG，
		// 不打 tag 会让下游拉不到镜像。
		ref, err := v.expand(protocol.OutputRef(st.Image))
		if err != nil {
			return nil, &errs.Invalid{Field: protocol.StageField(c.Name, "image"), Value: st.Image, Reason: err.Error()}
		}
		argv = append(argv, "--tag", ref)
	}
	for _, name := range slices.Sorted(maps.Keys(ri.Contexts)) {
		argv = append(argv, "--build-context", name+"="+ri.Contexts[name])
	}
	for _, name := range slices.Sorted(maps.Keys(ri.BuildArgs)) {
		argv = append(argv, "--build-arg", name+"="+ri.BuildArgs[name])
	}
	if v.platformFlag != "" {
		argv = append(argv, "--platform", v.platformFlag)
	}
	argv = append(argv, "--context", ri.Context)
	return argv, nil
}

// requirePath reports a declared path that does not exist.
//
// Staging areas inside the repo (repo/.build/…, repo/.cache/…) are skipped:
// the pipeline creates them while running, so they cannot exist at plan time.
// Only dot-components below the repo root count, so a checkout that happens to
// live under a hidden directory is still checked.
func (v vars) requirePath(field, raw, abs string, wantDir bool) error {
	if rel, err := filepath.Rel(v.repo, abs); err == nil && filepath.IsLocal(rel) {
		if checks.StagingPath(rel) {
			return nil
		}
	}
	st, err := os.Stat(abs)
	if err != nil {
		return &errs.Invalid{Field: field, Value: raw, Reason: "does not exist: " + abs}
	}
	if wantDir && !st.IsDir() {
		return &errs.Invalid{Field: field, Value: raw, Reason: "not a directory: " + abs}
	}
	return nil
}

// validateImageArgs enforces the build_args/ARG/ENV rules of the protocol.
//
// The Dockerfile is the source of truth for the key set: passing an undeclared
// key is silently ignored by the container runtime, and omitting an ARG without
// a default fails the build, so both must be caught before anything runs.
func validateImageArgs(stage string, rawArgs map[string]string, ri resolvedImage) error {
	df, err := checks.ParseDockerfileArgs(ri.File)
	if err != nil {
		return errs.Wrapf(err, "read Dockerfile of stage %q", stage)
	}
	findings := slices.Concat(df.ValidateBuildArgs(rawArgs), df.ValidateEnv())
	if len(findings) == 0 {
		return nil
	}
	lines := make([]string, 0, len(findings))
	for _, f := range findings {
		lines = append(lines, "stage "+stage+": "+f.Describe())
	}
	return errors.New(strings.Join(lines, "\n"))
}

// DockerfileTargets resolves the image stages of the selected targets into the
// absolute paths and build args the Dockerfile checks need.
func DockerfileTargets(f *pipeline.Config, lock *manifest.Manifest, opts Options) ([]checks.DockerfileTarget, error) {
	opts, err := opts.normalize()
	if err != nil {
		return nil, err
	}
	targets, err := selectTargets(f, opts.Target)
	if err != nil {
		return nil, err
	}
	var out []checks.DockerfileTarget
	for _, t := range targets {
		v, err := newVars(f, lock, opts, t)
		if err != nil {
			return nil, err
		}
		for _, st := range f.Stages.All() {
			img, ok := st.(pipeline.ImageStage)
			if !ok {
				continue
			}
			ri, err := resolveImage(v, img, opts.ConfigDir)
			if err != nil {
				return nil, err
			}
			name := img.Common().Name
			if !isGlobal(img) {
				name = protocol.StageName(name, t.ID)
			}
			out = append(out, checks.DockerfileTarget{
				Name:       name,
				Dockerfile: ri.File,
				Context:    ri.Context,
				Contexts:   ri.Contexts,
				Args:       ri.BuildArgs,
			})
		}
	}
	return out, nil
}

// archiveStage builds the stage that exports the archive of an image contract
// entry that declares an artifact (PRT-004 section 5.5).
//
// The archive is a first-class product: runtime sidecars ship as tar + sha256,
// not as a local image, so the export must be part of the plan instead of a
// hand-written script.
func archiveStage(v vars, st pipeline.ImageStage, targetID, configDir string) (Stage, bool, error) {
	c := st.Common()
	image, ok := v.file.FindImage(st.Image)
	if !ok || image.Artifact == "" {
		return Stage{}, false, nil
	}
	ref, err := v.expand(protocol.OutputRef(st.Image))
	if err != nil {
		return Stage{}, false, &errs.Invalid{Field: protocol.StageField(c.Name, "image"), Value: st.Image, Reason: err.Error()}
	}
	archive, err := v.expand(protocol.ArtifactRef(st.Image))
	if err != nil {
		return Stage{}, false, &errs.Invalid{Field: protocol.ImageField(st.Image, "artifact"), Value: image.Artifact, Reason: err.Error()}
	}
	tool, err := v.hostTool()
	if err != nil {
		return Stage{}, false, err
	}
	workdir, err := absPath(configDir, ".")
	if err != nil {
		return Stage{}, false, err
	}
	name := protocol.StageName(c.Name+".save", targetID)
	return Stage{
		Name:        name,
		Target:      targetID,
		Description: "导出镜像归档（tar + sha256）",
		Argv:        []string{tool, "image", "save", "--cli", "auto", "--image", ref, "--archive", archive, "--checksum"},
		Workdir:     workdir,
		Timeout:     DefaultTimeout,
	}, true, nil
}

// absPath 把相对路径按 base 绝对化。
func absPath(repo, p string) (string, error) {
	if p == "" {
		p = "."
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	joined := filepath.Join(repo, p)
	abs, err := filepath.Abs(joined)
	if err != nil {
		return "", errs.Wrap("resolve path "+p, err)
	}
	return abs, nil
}

// targetIDs 返回全部 target id（错误信息用）。
func targetIDs(f *pipeline.Config) []string {
	out := make([]string, 0, len(f.Project.Targets))
	for _, t := range f.Project.Targets {
		out = append(out, t.ID)
	}
	return out
}

// imageRefFor 拼出某个 target 下某镜像的引用。
func imageRefFor(f *pipeline.Config, t pipeline.Target, id string) string {
	return protocol.Image(protocol.Parts{
		Registry: f.Project.Registry,
		Project:  f.Metadata.Name,
		ID:       id,
		Arch:     t.Arch(),
		Variant:  t.Variant,
		Libc:     t.Libc,
	})
}
