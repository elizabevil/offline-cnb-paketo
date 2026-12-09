// Package plan 把 v2 流水线配置展开为可执行的阶段计划（绝对路径 + 最终 argv）。
package plan

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/ref"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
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
	// Project is the directory holding the pipeline config (absolute).
	Project string
	// Materials is the directory holding the manifest (absolute).
	Materials string
	// Repo is the workspace root (absolute).
	Repo string
	// Bundle is the material directory (absolute).
	Bundle string
	// Target selects a single target by id; empty means all targets.
	Target string
}

// Placeholders returns the supported variables and their resolved values for
// one target. With no target selected the first target is used.
func Placeholders(f *pipeline.File, lock *manifest.File, opts Options) ([]Placeholder, error) {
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

// Build 展开占位符、绝对化路径，按依赖拓扑排序生成执行计划。
func Build(f *pipeline.File, lock *manifest.File, opts Options) (*Plan, []errs.Warning, error) {
	if errsOut := f.Validate(); len(errsOut) > 0 {
		return nil, nil, errsOut[0]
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
	return p, nil, nil
}

// expandGlobal expands the stages that run once for the whole pipeline.
func expandGlobal(f *pipeline.File, lock *manifest.File, opts Options) ([]Stage, error) {
	var out []Stage
	for _, st := range f.Stages {
		if st.PerTarget != nil && *st.PerTarget {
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
		expanded, err := expandStage(f, st, vars, opts.Project, "")
		if err != nil {
			return nil, err
		}
		out = append(out, expanded)
	}
	return out, nil
}

// selectTargets picks the targets a plan covers. An empty id means all.
func selectTargets(f *pipeline.File, only string) ([]pipeline.Target, error) {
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
func expandTarget(f *pipeline.File, lock *manifest.File, opts Options, t pipeline.Target) ([]Stage, error) {
	vars, err := newVars(f, lock, opts, t)
	if err != nil {
		return nil, err
	}
	ordered, err := topoSort(f.Stages)
	if err != nil {
		return nil, err
	}
	out := make([]Stage, 0, len(ordered))
	for _, st := range ordered {
		if st.PerTarget != nil && !*st.PerTarget {
			// Global stage: expanded once by expandGlobal.
			continue
		}
		expanded, err := expandStage(f, st, vars, opts.Project, t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, expanded)
	}
	return out, nil
}

// topoSort orders stages so every stage comes after its needs.
func topoSort(stages []pipeline.Stage) ([]pipeline.Stage, error) {
	byName := map[string]pipeline.Stage{}
	for _, st := range stages {
		byName[st.Name] = st
	}
	indeg := map[string]int{}
	dependents := map[string][]string{}
	for _, st := range stages {
		indeg[st.Name] = 0
	}
	for _, st := range stages {
		for _, n := range st.Needs {
			if _, ok := byName[n]; !ok {
				continue
			}
			indeg[st.Name]++
			dependents[n] = append(dependents[n], st.Name)
		}
	}
	ready := make([]string, 0, len(stages))
	for _, st := range stages {
		if indeg[st.Name] == 0 {
			ready = append(ready, st.Name)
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
func expandStage(f *pipeline.File, st pipeline.Stage, vars vars, project, targetID string) (Stage, error) {
	argv, err := expandAll(vars, st.Kind, st)
	if err != nil {
		return Stage{}, err
	}
	workdir, err := absPath(project, st.Workdir)
	if err != nil {
		return Stage{}, err
	}
	timeout := DefaultTimeout
	if st.Timeout != "" {
		if timeout, err = time.ParseDuration(st.Timeout); err != nil {
			return Stage{}, &errs.Invalid{Field: "stages[" + st.Name + "].timeout", Value: st.Timeout, Reason: "expect duration like 10m"}
		}
	}
	env := make([]string, 0, len(st.Env))
	for _, k := range slices.Sorted(maps.Keys(st.Env)) {
		value, err := vars.expand(st.Env[k])
		if err != nil {
			return Stage{}, &errs.Invalid{Field: "stages[" + st.Name + "].env." + k, Value: st.Env[k], Reason: err.Error()}
		}
		env = append(env, k+"="+value)
	}
	name := st.Name
	if targetID != "" {
		// 同名 stage 在不同 target 下必须有可区分的名字：
		// --from / --until 按名字定位，否则无法只跑某个 target 的一段。
		name = st.Name + "@" + targetID
	}
	return Stage{
		Name: name, Target: targetID, Description: st.Description,
		Argv: argv, Workdir: workdir, Env: env,
		Timeout: timeout, ContinueOnError: st.ContinueOnError,
	}, nil
}

// expandAll builds the argv of a stage, by kind.
func expandAll(v vars, kind string, st pipeline.Stage) ([]string, error) {
	switch kind {
	case pipeline.KindImage:
		return expandImage(v, st)
	case pipeline.KindScript:
		args, err := expandList(v, st.ScriptSpec.Args, "stages["+st.Name+"].script.args")
		if err != nil {
			return nil, err
		}
		return append([]string{"sh", st.ScriptSpec.Script}, args...), nil
	case pipeline.KindCNB:
		args, err := expandList(v, st.CNBSpec.Args, "stages["+st.Name+"].cnb.args")
		if err != nil {
			return nil, err
		}
		return append([]string{"cnb", st.CNBSpec.Command}, args...), nil
	case pipeline.KindShell:
		return expandList(v, st.ShellSpec.Run, "stages["+st.Name+"].shell.run")
	}
	return nil, &errs.Invalid{Field: "stages[" + st.Name + "].kind", Value: kind, Reason: "unknown stage kind"}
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

// expandImage builds the argv of an image stage.
func expandImage(v vars, st pipeline.Stage) ([]string, error) {
	spec := st.ImageSpec
	buildArgs, err := v.buildArgs(spec, st.Name)
	if err != nil {
		return nil, err
	}
	dockerfile, err := v.expand(spec.Dockerfile)
	if err != nil {
		return nil, &errs.Invalid{Field: "stages[" + st.Name + "].image.dockerfile", Value: spec.Dockerfile, Reason: err.Error()}
	}
	argv := []string{"cnb", "image", "build", "--cli", "auto"}
	argv = append(argv, "--file", dockerfile)
	for _, name := range slices.Sorted(maps.Keys(spec.Contexts)) {
		value, err := v.expand(spec.Contexts[name])
		if err != nil {
			return nil, &errs.Invalid{Field: "stages[" + st.Name + "].image.contexts." + name, Value: spec.Contexts[name], Reason: err.Error()}
		}
		argv = append(argv, "--build-context", name+"="+value)
	}
	for _, name := range slices.Sorted(maps.Keys(buildArgs)) {
		argv = append(argv, "--build-arg", name+"="+buildArgs[name])
	}
	if v.platformFlag != "" {
		argv = append(argv, "--platform", v.platformFlag)
	}
	context := spec.Context
	if context == "" {
		context = "."
	} else {
		context, err = v.expand(context)
		if err != nil {
			return nil, &errs.Invalid{Field: "stages[" + st.Name + "].image.context", Value: spec.Context, Reason: err.Error()}
		}
	}
	argv = append(argv, "--context", context)
	return argv, nil
}

// joinAbs resolves p against base unless p is already absolute.
func joinAbs(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}

// absPath 把相对路径按仓库根绝对化。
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
func targetIDs(f *pipeline.File) []string {
	out := make([]string, 0, len(f.Project.Targets))
	for _, t := range f.Project.Targets {
		out = append(out, t.ID)
	}
	return out
}

// imageRefFor 拼出某个 target 下某镜像的引用。
func imageRefFor(f *pipeline.File, t pipeline.Target, id string) string {
	return ref.Image(ref.Parts{
		Registry: f.Project.Registry,
		Project:  f.Metadata.Name,
		ID:       id,
		Arch:     archOf(t.Platform),
		Variant:  t.Variant,
		Libc:     t.Libc,
	})
}

// archOf 从平台名取出架构部分。
func archOf(platform string) string {
	if i := strings.Index(platform, "-"); i >= 0 {
		return platform[i+1:]
	}
	return platform
}
