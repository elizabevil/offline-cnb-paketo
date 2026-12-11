// Package plan 把流水线配置展开成可执行的阶段计划。
//
// 一个 plan 覆盖若干 target：每个 target 展开一遍产出镜像与步骤，按 needs
// 拓扑排序；占位符在展开时求值，路径全部绝对化。
package plan

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"learn-cnb-paketo/tools/cnb/internal/dockerfile"
	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// Plan 是一个流水线在选定 target 上的执行计划。
type Plan struct {
	// Project 是 [metadata].name。
	Project string
	// Bundle 是物料目录（绝对）。
	Bundle string
	// Targets 是计划覆盖的 target id。
	Targets []string
	// Stages 是展开后的阶段，按执行顺序。
	Stages []Stage
}

// Stage 是一个可执行的阶段。
type Stage struct {
	// Name 是阶段名：<节点名>@<target>（全局阶段没有后缀）。
	Name string
	// Target 是该阶段所属的 target（全局阶段为空）。
	Target string
	// Description 是阶段说明。
	Description string
	// Argv 是执行命令。
	Argv []string
	// Workdir 是工作目录（绝对）。
	Workdir string
	// Env 是附加环境变量。
	Env []string
	// Timeout 是执行超时。
	Timeout time.Duration
	// ContinueOnError 表示失败后继续。
	ContinueOnError bool
	// InputPaths 是该阶段引用到的输入产物：input id → 绝对路径。
	//
	// 只记真正引用到的：某个阶段没引用，就不该被"上游产物缺失"阻塞。
	// 路径按 target 解析（from 里可以带 ${target.platform}），所以逐阶段存。
	InputPaths map[string]string
}

// DefaultTimeout 是阶段未声明 timeout 时的默认上限。
const DefaultTimeout = 30 * time.Minute

// Options 是生成计划所需的上下文。
type Options struct {
	// Target 只生成该 target 的计划；空表示全部。
	Target string
	// ConfigDir 是 pipeline 配置文件所在目录（路径锚点）。
	ConfigDir string
	// Materials 是物料清单目录。
	Materials string
	// Repo 是仓库根（绝对）。
	Repo string
	// Bundle 是物料目录（绝对）。
	Bundle string
	// ValidatePaths 为真时 stat 配置声明的路径（check 用）。
	ValidatePaths bool
}

// normalize 让 root 解析为绝对路径，保证同一份配置在任何工作目录下等价。
func (o Options) normalize() (Options, error) {
	for _, p := range []*string{&o.ConfigDir, &o.Materials, &o.Repo, &o.Bundle} {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return o, errs.Wrap("resolve "+*p, err)
		}
		*p = abs
	}
	return o, nil
}

// Placeholders 返回某个 target 下全部受控占位符及其取值（自省用）。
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
		return nil, &errs.Missing{What: pipeline.FieldTargets}
	}
	v, err := newVars(f, lock, opts, targets[0])
	if err != nil {
		return nil, err
	}
	return v.Table(), nil
}

// kindTarget 是 target 维度在错误信息里的名字。
const kindTarget = "target"

// node 是执行图里的一个节点：产出镜像或步骤。
//
// 两类节点共用一个命名空间（镜像 id 与步骤名互斥），needs 才能统一引用。
type node struct {
	name string
	// output 非空表示这是产出镜像节点。
	output *pipeline.Output
	// stage 非空表示这是步骤节点。
	stage pipeline.Stage
}

// global 表示该节点是全局步骤（per_target = false），只跑一次。
func (n node) global() bool {
	if n.stage == nil {
		return false
	}
	c := n.stage.Common()
	return c.PerTarget != nil && !*c.PerTarget
}

// Build 展开占位符、绝对化路径，按依赖拓扑排序生成执行计划。
func Build(f *pipeline.Config, lock *manifest.Manifest, opts Options) (*Plan, error) {
	if errsOut := f.Validate(); len(errsOut) > 0 {
		return nil, errsOut[0]
	}
	opts, err := opts.normalize()
	if err != nil {
		return nil, err
	}
	targets, err := selectTargets(f, opts.Target)
	if err != nil {
		return nil, err
	}
	nodes, err := graphNodes(f)
	if err != nil {
		return nil, err
	}
	ordered, err := topoSort(nodes)
	if err != nil {
		return nil, err
	}
	p := &Plan{Project: f.Metadata.Name, Bundle: opts.Bundle}
	for _, t := range targets {
		p.Targets = append(p.Targets, t.ID)
	}
	// 全局步骤只展开一次，放在所有 target 之前。
	for _, n := range ordered {
		if !n.global() {
			continue
		}
		if len(f.Images.Targets) == 0 {
			continue
		}
		vars, err := newVars(f, lock, opts, f.Images.Targets[0])
		if err != nil {
			return nil, err
		}
		expanded, err := expandStage(n.stage, vars, opts.ConfigDir, "")
		if err != nil {
			return nil, err
		}
		p.Stages = append(p.Stages, expanded)
	}
	for _, t := range targets {
		stages, err := expandTarget(f, lock, opts, t, ordered)
		if err != nil {
			return nil, err
		}
		p.Stages = append(p.Stages, stages...)
	}
	if err := checkStageNames(p.Stages); err != nil {
		return nil, err
	}
	return p, nil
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

// graphNodes 收集执行图的所有节点（产出镜像 + 步骤）。
func graphNodes(f *pipeline.Config) ([]node, error) {
	var out []node
	for i := range f.Images.Outputs {
		o := f.Images.Outputs[i]
		out = append(out, node{name: o.ID, output: &o})
	}
	for _, st := range f.Stages.All() {
		out = append(out, node{name: st.Common().Name, stage: st})
	}
	return out, nil
}

// selectTargets picks the targets a plan covers. An empty id means all.
//
// only 可以是 target id，也可以是坐标 "<platform>/<variant>/<libc>"——坐标是
// target 的三个字段，脚本只知道坐标时不必知道 id 怎么拼。
func selectTargets(f *pipeline.Config, only string) ([]pipeline.Target, error) {
	if only == "" {
		return f.Images.Targets, nil
	}
	if t, ok := f.FindTarget(only); ok {
		return []pipeline.Target{*t}, nil
	}
	if coord, ok := parseCoordinate(only); ok {
		var hits []pipeline.Target
		for _, t := range f.Images.Targets {
			if t.Platform == coord.platform && t.Variant == coord.variant && t.Libc == coord.libc {
				hits = append(hits, t)
			}
		}
		switch len(hits) {
		case 1:
			return hits, nil
		case 0:
			return nil, &errs.NotFound{Kind: kindTarget, Ref: only, Known: targetIDs(f)}
		default:
			ids := make([]string, 0, len(hits))
			for _, t := range hits {
				ids = append(ids, t.ID)
			}
			return nil, &errs.Invalid{
				Field:  kindTarget,
				Value:  only,
				Reason: "coordinate matches several targets: " + strings.Join(ids, ", "),
			}
		}
	}
	return nil, &errs.NotFound{Kind: "target", Ref: only, Known: targetIDs(f)}
}

// coordinate 是 target 的坐标：平台 / 变体 / libc。
type coordinate struct {
	platform string
	variant  string
	libc     string
}

// parseCoordinate 解析 "<platform>/<variant>/<libc>"。
func parseCoordinate(s string) (coordinate, bool) {
	parts := strings.Split(s, "/")
	if len(parts) != 3 {
		return coordinate{}, false
	}
	if slices.Contains(parts, "") {
		return coordinate{}, false
	}
	return coordinate{platform: parts[0], variant: parts[1], libc: parts[2]}, true
}

// expandTarget expands every node for one target, in topological order.
func expandTarget(f *pipeline.Config, lock *manifest.Manifest, opts Options, t pipeline.Target, ordered []node) ([]Stage, error) {
	vars, err := newVars(f, lock, opts, t)
	if err != nil {
		return nil, err
	}
	out := make([]Stage, 0, len(ordered))
	for _, n := range ordered {
		if n.global() {
			// 全局步骤由 Build 展开一次。
			continue
		}
		if n.output != nil {
			expanded, err := expandOutput(vars, *n.output, opts.ConfigDir, t.ID)
			if err != nil {
				return nil, err
			}
			out = append(out, expanded)
			archive, ok, err := archiveStage(vars, *n.output, t.ID, opts.ConfigDir)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, archive)
			}
			continue
		}
		expanded, err := expandStage(n.stage, vars, opts.ConfigDir, t.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, expanded)
	}
	return out, nil
}

// topoSort orders nodes so every node comes after its needs.
func topoSort(nodes []node) ([]node, error) {
	byName := map[string]node{}
	for _, n := range nodes {
		byName[n.name] = n
	}
	indeg := map[string]int{}
	dependents := map[string][]string{}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	for _, n := range nodes {
		indeg[n.name] = 0
	}
	for _, n := range nodes {
		for _, dep := range nodeNeeds(n) {
			if !slices.Contains(names, dep) {
				continue
			}
			indeg[n.name]++
			dependents[dep] = append(dependents[dep], n.name)
		}
	}
	ready := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if indeg[n.name] == 0 {
			ready = append(ready, n.name)
		}
	}
	slices.Sort(ready)
	out := make([]node, 0, len(nodes))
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
	if len(out) != len(nodes) {
		return nil, &errs.Invalid{Field: "stages.needs", Value: "cycle", Reason: "dependency cycle detected"}
	}
	return out, nil
}

// nodeNeeds 返回节点的依赖（镜像的 needs 或步骤的 needs）。
func nodeNeeds(n node) []string {
	if n.output != nil {
		return n.output.Needs
	}
	return n.stage.Common().Needs
}

// insertSorted inserts a name into a sorted slice.
func insertSorted(list []string, name string) []string {
	i := slices.Index(list, name)
	if i < 0 {
		return append(list, name)
	}
	return list
}

// expandStage expands one step into a runnable stage.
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
		InputPaths: inputPaths(vars, st),
	}, nil
}

// inputPaths 返回该阶段引用到的输入产物：input id → 绝对路径。
//
// 只记真正引用到的（${artifact.<id>} 且该 id 是 [[images.inputs]]）：
// 某个阶段没引用，就不该被"上游产物缺失"阻塞。
func inputPaths(vars vars, st pipeline.Stage) map[string]string {
	var raw []string
	switch s := st.(type) {
	case pipeline.CNBStage:
		raw = s.Args
	case pipeline.ScriptStage:
		raw = s.Args
	case pipeline.ShellStage:
		raw = s.Run
	}
	if len(raw) == 0 || vars.file == nil {
		return nil
	}
	inputs := map[string]bool{}
	for _, in := range vars.file.Images.Inputs {
		inputs[in.ID] = true
	}
	out := map[string]string{}
	for _, item := range raw {
		for _, name := range protocol.PlaceholderNames(item) {
			id, ok := protocol.ArtifactID(name)
			if !ok || !inputs[id] {
				continue
			}
			if path, ok := vars.inputPaths[id]; ok {
				out[id] = path
			}
		}
	}
	return out
}

// expandAll builds the argv of a step, by kind.
func expandAll(v vars, st pipeline.Stage, configDir string) ([]string, error) {
	c := st.Common()
	switch s := st.(type) {
	case pipeline.ScriptStage:
		args, err := expandList(v, s.Args, protocol.StageField(c.Name, "script.args"))
		if err != nil {
			return nil, err
		}
		script, err := expandPath(v, s.Command, configDir, protocol.StageField(c.Name, "script.command"))
		if err != nil {
			return nil, err
		}
		if v.validatePaths {
			if err := v.requirePath(protocol.StageField(c.Name, "script.command"), s.Command, script, false); err != nil {
				return nil, err
			}
		}
		return append([]string{"sh", script}, args...), nil
	case pipeline.CNBStage:
		args, err := expandList(v, s.Args, protocol.StageField(c.Name, "cnb.args"))
		if err != nil {
			return nil, err
		}
		tool, err := resolveCommand(v, s.Command, configDir, protocol.StageField(c.Name, "cnb.command"))
		if err != nil {
			return nil, err
		}
		return append([]string{tool}, args...), nil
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

// resolveCommand 解析可执行文件：含 "/" 视为路径，否则按 PATH 查找。
func resolveCommand(v vars, raw, configDir, field string) (string, error) {
	expanded, err := v.expand(raw)
	if err != nil {
		return "", &errs.Invalid{Field: field, Value: raw, Reason: err.Error()}
	}
	if !strings.Contains(expanded, "/") {
		path, err := exec.LookPath(expanded)
		if err != nil {
			return "", &errs.Invalid{Field: field, Value: expanded, Reason: "not found in PATH"}
		}
		return path, nil
	}
	return absPath(configDir, expanded)
}

// resolvedImage 是产出镜像在当前 target 下解析后的配方。
//
// 所有路径都是绝对路径：配置里的路径锚定 pipeline 配置文件所在目录，而 argv 会在 stage 的
// workdir 下执行，只有绝对化才能让"校验看的文件"和"构建用的文件"是同一个。
type resolvedImage struct {
	// Command 是可执行文件的绝对路径。
	Command string
	// File 是 Dockerfile 的绝对路径。
	File string
	// Context 是构建上下文的绝对路径。
	Context string
	// Contexts 是命名构建上下文的绝对路径。
	Contexts map[string]string
	// BuildArgs 是已展开的构建参数。
	BuildArgs map[string]string
}

// resolveImage 解析产出镜像的可执行文件、Dockerfile、上下文与构建参数。
func resolveImage(v vars, o pipeline.Output, configDir string) (resolvedImage, error) {
	r := recipeFor(v, o)
	field := protocol.FieldPath(protocol.FieldOutputs, o.ID)
	command, err := resolveCommand(v, r.Command, configDir, protocol.FieldPath(field, protocol.FieldCommand))
	if err != nil {
		return resolvedImage{}, err
	}
	buildArgs, err := v.buildArgs(o, protocol.FieldPath(field, ""))
	if err != nil {
		return resolvedImage{}, err
	}
	file, err := expandPath(v, r.Dockerfile, configDir, protocol.FieldPath(field, protocol.FieldDockerfile))
	if err != nil {
		return resolvedImage{}, err
	}
	context := configDir // 未声明 context 时默认配置目录（"."）
	if r.Context != "" {
		if context, err = expandPath(v, r.Context, configDir, protocol.FieldPath(field, protocol.FieldContext)); err != nil {
			return resolvedImage{}, err
		}
	}
	contexts := make(map[string]string, len(r.Contexts))
	for name, raw := range r.Contexts {
		value, err := expandPath(v, raw, configDir, protocol.FieldPath(field, protocol.FieldContexts+"."+name))
		if err != nil {
			return resolvedImage{}, err
		}
		contexts[name] = value
	}
	return resolvedImage{Command: command, File: file, Context: context, Contexts: contexts, BuildArgs: buildArgs}, nil
}

// expandPath 展开占位符并把路径绝对化（路径锚定 pipeline 配置文件所在目录）。
func expandPath(v vars, raw, configDir, field string) (string, error) {
	expanded, err := v.expand(raw)
	if err != nil {
		return "", &errs.Invalid{Field: field, Value: raw, Reason: err.Error()}
	}
	return absPath(configDir, expanded)
}

// expandOutput builds the argv of an image output and validates its build args
// against the Dockerfile (PRT-004 sections 5.1.2 and 5.1.3).
func expandOutput(v vars, o pipeline.Output, configDir, targetID string) (Stage, error) {
	ri, err := resolveImage(v, o, configDir)
	if err != nil {
		return Stage{}, err
	}
	field := protocol.FieldPath(protocol.FieldOutputs, o.ID)
	if err := validateImageArgs(o.ID, v.rawBuildArgs(o), ri); err != nil {
		return Stage{}, err
	}
	if v.validatePaths {
		// command 不做存在性校验：它是 cnb 二进制（构建产物），与
		// [[stages.cnb]] 同理；只有仓库内脚本（script kind）才校验。
		if err := v.requirePath(protocol.FieldPath(field, protocol.FieldContext), o.Context, ri.Context, true); err != nil {
			return Stage{}, err
		}
		for _, name := range slices.Sorted(maps.Keys(ri.Contexts)) {
			if err := v.requirePath(protocol.FieldPath(field, protocol.FieldContexts+"."+name), o.Context, ri.Contexts[name], true); err != nil {
				return Stage{}, err
			}
		}
	}
	ref, err := v.expand(protocol.OutputRef(o.ID))
	if err != nil {
		return Stage{}, &errs.Invalid{Field: protocol.FieldPath(field, "id"), Value: o.ID, Reason: err.Error()}
	}
	argv := append([]string{ri.Command}, pipeline.ImageBuildArgs()...)
	argv = append(argv, "--cli", "auto")
	argv = append(argv, "--file", ri.File)
	argv = append(argv, "--tag", ref)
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
	workdir, err := absPath(configDir, ".")
	if err != nil {
		return Stage{}, err
	}
	return Stage{
		Name:        protocol.StageName(o.ID, targetID),
		Target:      targetID,
		Description: o.Description,
		Argv:        argv,
		Workdir:     workdir,
		Timeout:     DefaultTimeout,
	}, nil
}

// requirePath reports a declared path that does not exist.
//
// Staging areas inside the repo (repo/.build/…, repo/.cache/…) are skipped:
// the pipeline creates them while running, so they cannot exist at plan time.
// Only dot-components below the repo root count, so a checkout that happens to
// live under a hidden directory is still checked.
func (v vars) requirePath(field, raw, abs string, wantDir bool) error {
	if rel, err := filepath.Rel(v.repo, abs); err == nil && filepath.IsLocal(rel) {
		if dockerfile.StagingPath(rel) {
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
func validateImageArgs(name string, rawArgs map[string]string, ri resolvedImage) error {
	df, err := dockerfile.ParseArgs(ri.File)
	if err != nil {
		return errs.Wrapf(err, "read Dockerfile of %q", name)
	}
	findings := slices.Concat(df.ValidateBuildArgs(rawArgs), df.ValidateEnv())
	if len(findings) == 0 {
		return nil
	}
	lines := make([]string, 0, len(findings))
	for _, f := range findings {
		lines = append(lines, name+": "+f.Describe())
	}
	return errors.New(strings.Join(lines, "\n"))
}

// DockerfileTargets resolves the image outputs of the selected targets into the
// absolute paths and build args the Dockerfile checks need.
func DockerfileTargets(f *pipeline.Config, lock *manifest.Manifest, opts Options) ([]dockerfile.Target, error) {
	opts, err := opts.normalize()
	if err != nil {
		return nil, err
	}
	targets, err := selectTargets(f, opts.Target)
	if err != nil {
		return nil, err
	}
	var out []dockerfile.Target
	for _, t := range targets {
		v, err := newVars(f, lock, opts, t)
		if err != nil {
			return nil, err
		}
		for _, o := range f.Images.Outputs {
			ri, err := resolveImage(v, o, opts.ConfigDir)
			if err != nil {
				return nil, err
			}
			out = append(out, dockerfile.Target{
				Name:       protocol.StageName(o.ID, t.ID),
				Dockerfile: ri.File,
				Context:    ri.Context,
				Contexts:   ri.Contexts,
				Args:       ri.BuildArgs,
			})
		}
	}
	return out, nil
}

// archiveStage builds the stage that exports the archive of an image output
// that declares an artifact (PRT-004 section 5.5).
//
// The archive is a first-class product: runtime sidecars ship as tar + sha256,
// not as a local image, so the export must be part of the plan instead of a
// hand-written script.
func archiveStage(v vars, o pipeline.Output, targetID, configDir string) (Stage, bool, error) {
	if o.Artifact == "" {
		return Stage{}, false, nil
	}
	ri, err := resolveImage(v, o, configDir)
	if err != nil {
		return Stage{}, false, err
	}
	ref, err := v.expand(protocol.OutputRef(o.ID))
	if err != nil {
		return Stage{}, false, &errs.Invalid{Field: protocol.FieldPath(protocol.FieldOutputs, o.ID+".id"), Value: o.ID, Reason: err.Error()}
	}
	archive, err := v.artifactPathOf(o)
	if err != nil {
		return Stage{}, false, err
	}
	workdir, err := absPath(configDir, ".")
	if err != nil {
		return Stage{}, false, err
	}
	name := protocol.StageName(o.ID+".save", targetID)
	return Stage{
		Name:        name,
		Target:      targetID,
		Description: "export image archive (tar + sha256)",
		Argv:        imageSaveArgv(ri.Command, ref, archive),
		Workdir:     workdir,
		Timeout:     DefaultTimeout,
	}, true, nil
}

// imageSaveArgv 拼出导出镜像归档的 argv。
func imageSaveArgv(command, ref, archive string) []string {
	argv := append([]string{command}, pipeline.ImageSaveArgs()...)
	argv = append(argv, "--cli", "auto", "--image", ref, "--archive", archive, "--checksum")
	return argv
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
func targetIDs(f *pipeline.Config) []string { return protocol.IDs(f.Images.Targets) }

// imageRefFor 拼出某个 target 下某镜像的引用。
func imageRefFor(f *pipeline.Config, t pipeline.Target, o pipeline.Output) string {
	return protocol.Parts{
		Registry: t.Registry(f.Images.OutputRegistry),
		Project:  f.Metadata.Name,
		Name:     o.Name,
		ID:       o.ID,
		Arch:     t.Arch(),
		Variant:  t.Variant,
		Libc:     t.Libc,
		Tag:      t.Tag,
	}.Image()
}
