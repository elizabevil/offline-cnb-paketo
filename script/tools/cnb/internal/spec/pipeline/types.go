// Package pipeline 定义流水线配置（cnb/v2）的解析与校验。
//
// 与 v1（internal/spec/profile）的关系：v2 是一次破坏性替换，v1 不再解析。
// 规范见 docs/design/base/protocol/PRT-004-pipeline-protocol.md。
package pipeline

import (
	"fmt"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// 下面这些「枚举字符串」都用定义类型承载，而不是裸 string：
// 字段一旦声明成该类型，就只能拿常量赋值/比较，拼错在编译期就暴露。

// APIVersion 是协议版本号（顶层 apiVersion）。
type APIVersion string

// APIVersionV2 是当前唯一支持的版本。
const APIVersionV2 APIVersion = "cnb/v2"

// ResourceKind 是资源类型（顶层 kind）。
type ResourceKind string

// KindPipeline 是流水线资源类型。
const KindPipeline ResourceKind = "Pipeline"

// StageKind 是 stage 类型（stages[].kind）。
type StageKind string

const (
	// KindImage 构建镜像并产出镜像引用（可选产出归档）。
	KindImage StageKind = "image"
	// KindScript 执行一个仓库内脚本。
	KindScript StageKind = "script"
	// KindCNB 调用 cnb 自身的子命令。
	KindCNB StageKind = "cnb"
	// KindShell 执行自由 argv；必须用 requires 列出要校验的文件。
	KindShell StageKind = "shell"
)

// StageKinds 返回全部合法的 stage 类型。
func StageKinds() []StageKind {
	return []StageKind{KindImage, KindScript, KindCNB, KindShell}
}

// stageKindNames 返回全部 stage 类型的字符串形式（错误信息用）。
func stageKindNames() []string {
	names := make([]string, 0, len(StageKinds()))
	for _, k := range StageKinds() {
		names = append(names, string(k))
	}
	return names
}

// ImageMode 是镜像契约的产出模式（images[].mode）。
type ImageMode string

const (
	// ModeProduce 表示本项目产出该镜像。
	ModeProduce ImageMode = "produce"
	// ModeConsume 表示本项目从上游 bundle 加载该镜像。
	ModeConsume ImageMode = "consume"
)

// C 运行库取值（project.targets[].libc）。
const (
	// LibcGNU 是 glibc。
	LibcGNU = "gnu"
	// LibcMusl 是 musl。
	LibcMusl = "musl"
)

// 错误信息里的字段名。
const (
	FieldAPIVersion = "apiVersion"
	FieldKind       = "kind"
	FieldMetadata   = "metadata.name"
	FieldProject    = "project"
	FieldTargets    = "project.targets"
	FieldVariants   = "project.variants"
	FieldBase       = "base"
	FieldAssets     = "project.assets"
	FieldImages     = "images"
	FieldStages     = "stages"
)

// File 是流水线配置的根结构。
type File struct {
	APIVersion APIVersion   `toml:"apiVersion"`
	Kind       ResourceKind `toml:"kind"`
	Metadata   Metadata     `toml:"metadata"`
	Project    Project      `toml:"project"`
	// Base 是基础镜像声明：<名称> → 声明。
	Base map[string]Base `toml:"base"`
	// Variants 是变体声明：<名称> → 声明。
	Variants map[string]Variant `toml:"variants"`
	Images   []Image            `toml:"images"`
	Stages   []Stage            `toml:"stages"`
}

// Metadata 是资源元信息。
type Metadata struct {
	Name string `toml:"name"`
}

// Project 是项目标识、target 清单与物料声明。
type Project struct {
	// Assets 是物料清单路径，相对本配置文件。
	Assets string `toml:"assets,omitempty"`
	// Registry 是推送镜像的仓库前缀（默认 localhost）。
	Registry string `toml:"registry,omitempty"`
	// HostTool 是执行各阶段的 cnb 二进制路径，相对仓库根。
	//
	// 它是**执行器**，与 target 描述的目标不是一回事：arm64 目标可以由
	// amd64 宿主上的 amd64 二进制驱动。默认取
	// script/bin/cnb-${runtime.host.os}-${runtime.host.arch}。
	HostTool string `toml:"host_tool,omitempty"`
	// Targets 是显式列出的构建目标；不做矩阵展开。
	Targets []Target `toml:"targets"`
	// Materials 声明本项目用到的物料 id；版本统一取清单，不在此声明。
	//
	// 键名与 [project.assets] 的路径字段同名会与 TOML 冲突，故放在
	// [project.materials] 下。
	Materials map[string]Asset `toml:"materials,omitempty"`
}

// Target 是一个构建目标：平台 × 变体 × libc 的一个具体组合。
type Target struct {
	// ID 是目标的稳定标识，用于 tag、归档名与命令行参数。
	ID string `toml:"id"`
	// Platform 是目标平台，如 linux-amd64。
	Platform string `toml:"platform"`
	// Variant 是变体名，对应 [project.variants] 的一段。
	Variant string `toml:"variant"`
	// Libc 是 C 运行库：gnu | musl。
	Libc string `toml:"libc"`
	// Default 标记该 component 的默认变体。
	Default bool `toml:"default,omitempty"`
}

// Base 是一个上游基础镜像。
//
// 上游不保证提供 multi-arch manifest，所以架构差异必须显式声明：
// MultiArch 为真时所有平台共用 Image，否则必须逐平台给出 Platforms。
type Base struct {
	// MultiArch 为真表示 Image 是 manifest list，各平台通用。
	MultiArch bool `toml:"multi_arch,omitempty"`
	// Image 是 multi-arch 上游的镜像引用。
	Image string `toml:"image,omitempty"`
	// Platforms 是逐平台的上游镜像引用，键是平台名（linux-amd64）。
	//
	// 用标准 TOML 子表承载：
	//
	//	[base.debian.platforms]
	//	linux-amd64 = "…debian:trixie-slim"
	Platforms map[string]string `toml:"platforms,omitempty"`
}

// Variant 是变体维度：base 镜像是 (platform, variant) 的函数。
type Variant struct {
	// Base 是该变体的基础镜像名（对应 [base] 的一段）。
	Base string `toml:"base,omitempty"`
	// Prep 是 prep 阶段用的基础镜像名；留空表示该变体没有 prep 阶段。
	Prep string `toml:"prep,omitempty"`
}

// Asset 声明本项目用到的物料 id。版本不在此声明，唯一来源是清单。
type Asset struct{}

// Image 是镜像契约条目（取代 v1 的 docker/variants/*/images.toml）。
type Image struct {
	// ID 是逻辑镜像 id，不含变体。
	ID string `toml:"id"`
	// Component 是逻辑组件，如 base / builder / runtime/pind。
	Component string `toml:"component"`
	// Mode 是产出模式：produce（本项目产出）或 consume（从上游加载）。
	Mode ImageMode `toml:"mode"`
	// Artifact 是归档文件名，可用 ${target.variant}；留空表示只产出镜像引用。
	Artifact string `toml:"artifact,omitempty"`
	// Requires 列出额外需要的物料 id。
	Requires []string `toml:"requires,omitempty"`
	// Tests 列出该镜像的验收脚本。
	Tests []string `toml:"tests,omitempty"`
}

// Stage 是一个执行步骤。
type Stage struct {
	// Name 是阶段名，全局唯一。
	Name string `toml:"name"`
	// Description 只做说明，不影响执行。
	Description string `toml:"description,omitempty"`
	// Needs 列出前置阶段；执行按依赖拓扑排序。
	Needs []string `toml:"needs,omitempty"`
	// Kind 是阶段类型。
	Kind StageKind `toml:"kind"`
	// PerTarget 为假表示该阶段全局只跑一次（默认每个 target 各跑一次）。
	PerTarget *bool `toml:"per_target,omitempty"`
	// Workdir 是工作目录，相对项目根。
	Workdir string `toml:"workdir,omitempty"`
	// Env 是附加到进程的环境变量。
	Env map[string]string `toml:"env,omitempty"`
	// Timeout 是执行超时。
	Timeout string `toml:"timeout,omitempty"`
	// ContinueOnError 表示失败后继续。
	ContinueOnError bool `toml:"continueOnError,omitempty"`
	// ImageID 是 kind=image 时引用的镜像契约条目 id。
	//
	// 子表用 [stages.image]，故 id 不能也叫 image。
	ImageID string `toml:"image_id,omitempty"`
	// ImageSpec 是 kind=image 的专属字段。
	ImageSpec ImageSpec `toml:"image,omitempty"`
	// ScriptSpec 是 kind=script 的专属字段。
	ScriptSpec ScriptSpec `toml:"script,omitempty"`
	// CNBSpec 是 kind=cnb 的专属字段。
	CNBSpec CNBSpec `toml:"cnb,omitempty"`
	// ShellSpec 是 kind=shell 的专属字段。
	ShellSpec ShellSpec `toml:"shell,omitempty"`
}

// ImageSpec 是 kind=image 的字段。
type ImageSpec struct {
	// Dockerfile 是 Dockerfile 路径，相对项目根。
	Dockerfile string `toml:"dockerfile"`
	// Context 是构建上下文目录，相对项目根。
	Context string `toml:"context,omitempty"`
	// Contexts 是命名构建上下文，相对项目根。
	Contexts map[string]string `toml:"contexts,omitempty"`
	// BuildArgs 是公共构建参数。
	BuildArgs map[string]string `toml:"build_args,omitempty"`
	// Variants 是按变体追加的构建参数（按 key 合并）。
	Variants map[string]VariantArgs `toml:"variants,omitempty"`
}

// VariantArgs 是按变体的构建参数追加。
type VariantArgs struct {
	BuildArgs map[string]string `toml:"build_args,omitempty"`
}

// ScriptSpec 是 kind=script 的字段。
type ScriptSpec struct {
	// Script 是脚本路径，相对项目根。
	Script string `toml:"script"`
	// Args 是传给脚本的位置参数。
	Args []string `toml:"args,omitempty"`
}

// CNBSpec 是 kind=cnb 的字段。
type CNBSpec struct {
	// Command 是 cnb 的子命令名。
	Command string `toml:"command"`
	// Args 是子命令参数。
	Args []string `toml:"args,omitempty"`
}

// ShellSpec 是 kind=shell 的字段。
type ShellSpec struct {
	// Run 是自由 argv。
	Run []string `toml:"run"`
	// Requires 列出运行前必须存在的文件或目录（相对项目根）。
	Requires []string `toml:"requires,omitempty"`
}

// Validate 校验配置的结构性问题（不涉及文件系统与清单）。
func (f *File) Validate() []error {
	var out []error
	if f.APIVersion != APIVersionV2 {
		out = append(out, &errs.Invalid{
			Field:  FieldAPIVersion,
			Value:  string(f.APIVersion),
			Reason: fmt.Sprintf("expect %s (cnb/v1 is not supported; see docs/design/base/protocol/PRT-004-pipeline-protocol.md)", APIVersionV2),
		})
	}
	if f.Kind != KindPipeline {
		out = append(out, &errs.Invalid{Field: FieldKind, Value: string(f.Kind), Reason: "expect " + string(KindPipeline)})
	}
	if f.Metadata.Name == "" {
		out = append(out, &errs.Missing{What: FieldMetadata})
	}
	out = append(out, f.validateTargets()...)
	out = append(out, f.validateBases()...)
	out = append(out, f.validateVariants()...)
	out = append(out, f.validateImages()...)
	out = append(out, f.validateStages()...)
	return out
}

// validateTargets 校验 target 清单。
func (f *File) validateTargets() []error {
	var out []error
	if len(f.Project.Targets) == 0 {
		return append(out, &errs.Missing{What: FieldTargets})
	}
	seen := map[string]bool{}
	defaults := 0
	for i, t := range f.Project.Targets {
		path := fmt.Sprintf("%s[%d]", FieldTargets, i)
		if t.Default {
			defaults++
		}
		switch {
		case t.ID == "":
			out = append(out, &errs.Missing{What: path + ".id"})
		case seen[t.ID]:
			out = append(out, &errs.Invalid{Field: path + ".id", Value: t.ID, Reason: "duplicate target id"})
		default:
			seen[t.ID] = true
		}
		if t.Platform == "" {
			out = append(out, &errs.Missing{What: path + ".platform"})
		}
		if t.Variant == "" {
			out = append(out, &errs.Missing{What: path + ".variant"})
		}
		if t.Libc == "" {
			out = append(out, &errs.Missing{What: path + ".libc"})
		} else if t.Libc != LibcGNU && t.Libc != LibcMusl {
			out = append(out, &errs.Invalid{Field: path + ".libc", Value: t.Libc, Reason: "expect gnu or musl"})
		}
	}
	// default 标记取代 v1 的 [[image]].default：每个项目恰好一个默认 target。
	if defaults != 1 {
		out = append(out, &errs.Invalid{
			Field:  FieldTargets,
			Value:  fmt.Sprintf("%d default targets", defaults),
			Reason: "expect exactly one target with default = true",
		})
	}
	return out
}

// validateBases 校验基础镜像声明。
func (f *File) validateBases() []error {
	var out []error
	for name, b := range f.Base {
		path := fmt.Sprintf("%s.%s", FieldBase, name)
		switch {
		case b.MultiArch && b.Image == "":
			out = append(out, &errs.Missing{What: path + ".image"})
		case b.MultiArch && len(b.Platforms) > 0:
			out = append(out, &errs.Invalid{Field: path + ".platforms", Value: "set", Reason: "multi_arch base must not declare per-platform values"})
		case !b.MultiArch && b.Image != "":
			out = append(out, &errs.Invalid{Field: path + ".image", Value: b.Image, Reason: "non-multi_arch base must declare per-platform values"})
		case !b.MultiArch && len(b.Platforms) == 0:
			out = append(out, &errs.Missing{What: path + ".platforms"})
		}
	}
	return out
}

// validateVariants 校验变体声明，并检查引用的基础镜像存在。
func (f *File) validateVariants() []error {
	var out []error
	bases := map[string]bool{}
	for name := range f.Base {
		bases[name] = true
	}
	seen := map[string]bool{}
	for name, v := range f.Variants {
		path := fmt.Sprintf("%s.%s", FieldVariants, name)
		seen[name] = true
		if v.Base == "" {
			out = append(out, &errs.Missing{What: path + ".base"})
		} else if !bases[v.Base] {
			out = append(out, &errs.NotFound{Kind: FieldBase, Ref: v.Base, Known: baseNames(f.Base)})
		}
		if v.Prep != "" && !bases[v.Prep] {
			out = append(out, &errs.NotFound{Kind: FieldBase, Ref: v.Prep, Known: baseNames(f.Base)})
		}
	}
	// target 引用的变体必须已声明
	for _, t := range f.Project.Targets {
		if t.Variant != "" && !seen[t.Variant] {
			out = append(out, &errs.NotFound{
				Kind:  "variant",
				Ref:   t.Variant,
				Known: variantNames(f.Variants),
			})
		}
	}
	return out
}

// validateImages 校验镜像契约。
func (f *File) validateImages() []error {
	var out []error
	seen := map[string]bool{}
	for i, im := range f.Images {
		path := fmt.Sprintf("%s[%d]", FieldImages, i)
		if im.ID == "" {
			out = append(out, &errs.Missing{What: path + ".id"})
			continue
		}
		if seen[im.ID] {
			out = append(out, &errs.Invalid{Field: path + ".id", Value: im.ID, Reason: "duplicate image id"})
		}
		seen[im.ID] = true
		if im.Component == "" {
			out = append(out, &errs.Missing{What: path + ".component"})
		}
		switch im.Mode {
		case ModeProduce, ModeConsume:
		case "":
			out = append(out, &errs.Missing{What: path + ".mode"})
		default:
			out = append(out, &errs.Invalid{Field: path + ".mode", Value: string(im.Mode), Reason: "expect produce or consume"})
		}
	}
	return out
}

// validateStages 校验 stage 的结构与依赖图。
func (f *File) validateStages() []error {
	var out []error
	if len(f.Stages) == 0 {
		return append(out, &errs.Missing{What: FieldStages})
	}
	seen := map[string]bool{}
	for i, st := range f.Stages {
		path := fmt.Sprintf("%s[%d]", FieldStages, i)
		switch {
		case st.Name == "":
			out = append(out, &errs.Missing{What: path + ".name"})
		case seen[st.Name]:
			out = append(out, &errs.Invalid{Field: path + ".name", Value: st.Name, Reason: "duplicate stage name"})
		default:
			seen[st.Name] = true
		}
		if !slices.Contains(StageKinds(), st.Kind) {
			out = append(out, &errs.Invalid{Field: path + ".kind", Value: string(st.Kind), Reason: "expect one of " + strings.Join(stageKindNames(), ", ")})
			continue
		}
		out = append(out, f.validateStageSpec(st, path)...)
	}
	// needs 指向的阶段必须存在
	for i, st := range f.Stages {
		for _, n := range st.Needs {
			if !seen[n] {
				out = append(out, &errs.NotFound{
					Kind:  "stage",
					Ref:   n,
					Known: stageNames(f.Stages),
				})
			}
		}
		_ = i
	}
	out = append(out, f.validateCycles()...)
	return out
}

// validateStageSpec 按 kind 校验各自的字段。
func (f *File) validateStageSpec(st Stage, path string) []error {
	var out []error
	switch st.Kind {
	case KindImage:
		if st.ImageID == "" {
			out = append(out, &errs.Missing{What: path + ".image"})
		}
		if st.ImageSpec.Dockerfile == "" {
			out = append(out, &errs.Missing{What: path + ".image.dockerfile"})
		}
	case KindScript:
		if st.ScriptSpec.Script == "" {
			out = append(out, &errs.Missing{What: path + ".script.script"})
		}
	case KindCNB:
		if st.CNBSpec.Command == "" {
			out = append(out, &errs.Missing{What: path + ".cnb.command"})
		}
	case KindShell:
		if len(st.ShellSpec.Run) == 0 {
			out = append(out, &errs.Missing{What: path + ".shell.run"})
		}
		if len(st.ShellSpec.Requires) == 0 {
			out = append(out, &errs.Invalid{
				Field:  path + ".shell.requires",
				Value:  "empty",
				Reason: "shell stages must list the files they need, otherwise nothing can be checked statically",
			})
		}
	}
	return out
}

// validateCycles 检查依赖图是否有环。
func (f *File) validateCycles() []error {
	deps := map[string][]string{}
	for _, st := range f.Stages {
		deps[st.Name] = st.Needs
	}
	state := map[string]int{} // 0 未访问，1 在栈上，2 已完成
	var walk func(name string, path []string) []error
	walk = func(name string, path []string) []error {
		switch state[name] {
		case 1:
			return []error{&errs.Invalid{
				Field:  FieldStages + ".needs",
				Value:  name,
				Reason: "dependency cycle: " + strings.Join(append(path, name), " -> "),
			}}
		case 2:
			return nil
		}
		state[name] = 1
		var out []error
		for _, n := range deps[name] {
			if _, ok := deps[n]; !ok {
				continue
			}
			out = append(out, walk(n, append(path, name))...)
		}
		state[name] = 2
		return out
	}
	var out []error
	for _, st := range f.Stages {
		out = append(out, walk(st.Name, nil)...)
	}
	return out
}

// FindImage 按 id 查找镜像契约条目。
func (f *File) FindImage(id string) (*Image, bool) {
	for i := range f.Images {
		if f.Images[i].ID == id {
			return &f.Images[i], true
		}
	}
	return nil, false
}

// FindBase 按名字查找基础镜像声明。
func (f *File) FindBase(name string) (*Base, bool) {
	b, ok := f.Base[name]
	return &b, ok
}

// FindVariant 按名字查找变体声明。
func (f *File) FindVariant(name string) (*Variant, bool) {
	v, ok := f.Variants[name]
	return &v, ok
}

// FindTarget 按 id 查找 target。
func (f *File) FindTarget(id string) (*Target, bool) {
	for i := range f.Project.Targets {
		if f.Project.Targets[i].ID == id {
			return &f.Project.Targets[i], true
		}
	}
	return nil, false
}

// baseNames 返回全部基础镜像名（错误信息用）。
func baseNames(bases map[string]Base) []string {
	out := make([]string, 0, len(bases))
	for name := range bases {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// variantNames 返回全部变体名（错误信息用）。
func variantNames(variants map[string]Variant) []string {
	out := make([]string, 0, len(variants))
	for name := range variants {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// stageNames 返回全部阶段名（错误信息用）。
func stageNames(stages []Stage) []string {
	out := make([]string, 0, len(stages))
	for _, s := range stages {
		out = append(out, s.Name)
	}
	return out
}
