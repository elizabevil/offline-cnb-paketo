// Package pipeline 定义流水线配置（cnb/v2）的解析与校验。
//
// 与 v1（internal/spec/profile）的关系：v2 是一次破坏性替换，v1 不再解析。
// 规范见 docs/design/base/protocol/PRT-004-pipeline-protocol.md，
// 形态提案见 docs/proposals/PRP-015-pipeline-protocol-shape.md。
package pipeline

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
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
	// KindScript 执行一个仓库内脚本。
	KindScript StageKind = "script"
	// KindCNB 调用 cnb 自身的子命令。
	KindCNB StageKind = "cnb"
	// KindShell 执行自由 argv；必须用 requires 列出要校验的文件。
	KindShell StageKind = "shell"
)

// C 运行库取值（targets[].libc）。
const (
	// LibcGNU 是 glibc。
	LibcGNU = "gnu"
	// LibcMusl 是 musl。
	LibcMusl = "musl"
)

// 配置键名由 protocol 包定义；这里做包内别名，校验代码不必到处写包名。
const (
	FieldAPIVersion = protocol.FieldAPIVersion
	FieldKind       = protocol.FieldKind
	FieldMetadata   = protocol.FieldMetadata

	FieldMaterials         = protocol.FieldMaterials
	FieldMaterialsManifest = protocol.FieldMaterialsManifest
	FieldMaterialsUse      = protocol.FieldMaterialsUse

	FieldImages               = protocol.FieldImages
	FieldImagesOutputRegistry = protocol.FieldImagesOutputRegistry
	FieldTargets              = protocol.FieldTargets
	FieldUpstreams            = protocol.FieldUpstreams
	FieldVariants             = protocol.FieldVariants
	FieldOutputs              = protocol.FieldOutputs
	FieldInputs               = protocol.FieldInputs

	FieldStages = protocol.FieldStages
)

// Config 是流水线配置的根结构。
type Config struct {
	APIVersion APIVersion   `toml:"apiVersion"`
	Kind       ResourceKind `toml:"kind"`
	Metadata   Metadata     `toml:"metadata"`
	// Materials 声明物料清单路径，以及每个平台需要哪些物料。
	Materials Materials `toml:"materials"`
	// Images 收集镜像相关的一切：输出坐标、上游镜像、变体、产出与读入。
	Images Images `toml:"images"`
	// Stages 是纯执行步骤（cnb / script / shell）。
	Stages Stages `toml:"stages"`
}

// Metadata 是资源元信息。
type Metadata struct {
	// Name 是资源名，同时作为镜像路径的默认段与 ${metadata.name}。
	Name string `toml:"name"`
}

// Materials 是物料段：清单路径 + 每个平台需要哪些物料。
type Materials struct {
	// Manifest 是物料清单路径，相对本配置文件；留空时调用方回退到 assets.toml。
	Manifest string `toml:"manifest,omitempty"`
	// Use 声明每个目标平台需要的物料 id。
	//
	// 不提供「默认所有平台」：需要哪些平台就列哪些平台；只在部分平台可用的
	// 物料，只出现在那些平台的列表里。
	Use map[string][]string `toml:"use"`
}

// Images 是镜像段：输出坐标、上游镜像、变体、产出与读入。
type Images struct {
	// OutputRegistry 是产出镜像的仓库前缀（默认 localhost）。
	//
	// 只作用于产出（${output.*}）；来源镜像在 [[images.upstreams]] 里写完整
	// 地址，与它无关。
	OutputRegistry string `toml:"output_registry,omitempty"`
	// Targets 是产出矩阵：显式列出，不做矩阵展开。
	Targets []Target `toml:"targets"`
	// Upstreams 是上游镜像定义，按 id 被变体引用。
	Upstreams []Upstream `toml:"upstreams"`
	// Variants 是变体定义，target 通过 id 引用。
	Variants []Variant `toml:"variants"`
	// Outputs 是本项目产出的镜像：身份 + 配方 + 产物位置。
	Outputs []Output `toml:"outputs"`
	// Inputs 是读入的镜像归档：产物由别处提供。
	Inputs []Input `toml:"inputs"`
}

// Target 是一个构建目标：平台 × 变体 × libc 的一个具体组合。
type Target struct {
	// ID 是目标的稳定标识，用于 tag、归档名与命令行参数。
	ID string `toml:"id"`
	// Platform 是目标平台，如 linux-amd64。
	Platform string `toml:"platform"`
	// Variant 是变体 id，对应 [[images.variants]] 的 id。
	Variant string `toml:"variant"`
	// Libc 是 C 运行库：gnu | musl。
	Libc string `toml:"libc"`
	// OutputRegistry 覆盖 [images].output_registry（该 target 的产出推到哪）。
	OutputRegistry string `toml:"output_registry,omitempty"`
	// Tag 覆盖默认 tag（<arch>-<variant>-<libc>）。
	Tag string `toml:"tag,omitempty"`
}

// Ident 实现 Identified：target 的 id。
func (t Target) Ident() string { return t.ID }

// Arch 返回该 target 的架构（linux-amd64 → amd64）。
func (t Target) Arch() string { return manifest.Platform(t.Platform).Arch() }

// ContainerPlatform 返回容器运行时要求的平台写法（linux-amd64 → linux/amd64）。
//
// 这是平台命名的唯一转换点：协议里一律用 <os>-<arch>，只在拼 --platform 时转换。
func (t Target) ContainerPlatform() string { return strings.Replace(t.Platform, "-", "/", 1) }

// Registry 返回该 target 的产出仓库前缀：局部覆盖优先，否则用全局默认。
func (t Target) Registry(global string) string {
	if t.OutputRegistry != "" {
		return t.OutputRegistry
	}
	return global
}

// Upstream 是一个上游镜像。
//
// 上游不保证提供 multi-arch manifest，所以架构差异必须显式声明：
// MultiArch 为真时所有平台共用 Image，否则必须逐平台给出 Platforms。
type Upstream struct {
	// ID 是上游镜像的逻辑名，变体通过 "upstreams.<id>" 引用。
	ID string `toml:"id"`
	// MultiArch 为真表示 Image 是 manifest list，各平台通用。
	MultiArch bool `toml:"multi_arch,omitempty"`
	// Image 是 multi-arch 上游的镜像引用。
	Image string `toml:"image,omitempty"`
	// Platforms 是逐平台的上游镜像引用，键是平台名（linux-amd64）。
	Platforms map[string]string `toml:"platforms,omitempty"`
}

// Ident 实现 Identified：上游的 id。
func (u Upstream) Ident() string { return u.ID }

// ImageFor 返回该上游在指定平台的镜像引用。
func (u Upstream) ImageFor(platform string) string {
	if u.MultiArch {
		return u.Image
	}
	return u.Platforms[platform]
}

// Variant 是变体维度：base 镜像是 (platform, variant) 的函数。
type Variant struct {
	// ID 是变体名，target 的 variant 字段引用它。
	ID string `toml:"id"`
	// Base 是上游引用，格式 "upstreams.<id>"。
	Base string `toml:"base"`
	// Prep 是 prep 阶段的上游引用，格式同 Base；留空表示没有 prep 阶段。
	Prep string `toml:"prep,omitempty"`
}

// Ident 实现 Identified：变体的 id。
func (v Variant) Ident() string { return v.ID }

// ParseUpstreamRef 解析 "upstreams.<id>"，返回 id 与是否合法。
func ParseUpstreamRef(ref string) (string, bool) {
	id, ok := protocol.UpstreamsID(ref)
	if !ok || strings.Contains(id, ".") {
		return "", false
	}
	return id, true
}

// Output 是本项目产出的镜像：身份 + 配方 + 产物位置。
//
// 一个条目回答"这个镜像是什么、怎么建、依赖谁、产物落在哪"：
// 配方与身份必须同处，否则读配置的人要在两段之间来回找。
type Output struct {
	// ID 是镜像 id，同时是执行图里的节点名（与步骤名同一命名空间）。
	ID string `toml:"id"`
	// Description 说明这个镜像是什么（必填）。
	Description string `toml:"description"`
	// Name 是发布的仓库路径（可含命名空间），留空表示 <metadata.name>/<id>。
	Name string `toml:"name,omitempty"`
	// Needs 列出前置节点（镜像 id 或步骤名）。
	Needs []string `toml:"needs,omitempty"`
	// Command 是执行构建的可执行文件（必填）。
	//
	// 含 "/" 视为路径（绝对路径或相对 pipeline 配置文件目录）；不含 "/" 视为
	// PATH 上的命令名。
	Command string `toml:"command"`
	// Dockerfile 是 Dockerfile 路径，相对 pipeline 配置文件所在目录。
	Dockerfile string `toml:"dockerfile"`
	// Context 是构建上下文目录，相对 pipeline 配置文件所在目录；留空表示配置目录。
	Context string `toml:"context,omitempty"`
	// Contexts 是命名构建上下文，相对 pipeline 配置文件所在目录。
	Contexts map[string]string `toml:"contexts,omitempty"`
	// BuildArgs 是公共构建参数。
	BuildArgs map[string]string `toml:"build_args,omitempty"`
	// Overrides 是按条件覆盖的配方（维度不锁死：variant / platform / libc / target）。
	Overrides []Override `toml:"overrides,omitempty"`
	// Outdir 是归档产出的目录；与 Artifact 成对出现。
	Outdir string `toml:"outdir,omitempty"`
	// Artifact 是归档文件名（不是路径）。
	Artifact string `toml:"artifact,omitempty"`
}

// Expanded 返回该产出条目里会被占位符展开的字段。
//
// command / dockerfile / context(s) / build_args / outdir / artifact 会被展开；
// id / name / description 是字面量，不在其中。
func (o Output) Expanded() []Expanded {
	out := []Expanded{
		expandedValue(protocol.FieldCommand, o.Command),
		expandedValue(protocol.FieldDockerfile, o.Dockerfile),
	}
	if o.Context != "" {
		out = append(out, expandedValue(protocol.FieldContext, o.Context))
	}
	out = append(out, expandedMap(protocol.FieldContexts, o.Contexts)...)
	out = append(out, expandedMap(protocol.FieldBuildArgs, o.BuildArgs)...)
	if o.Outdir != "" {
		out = append(out, expandedValue(protocol.FieldOutdir, o.Outdir))
	}
	if o.Artifact != "" {
		out = append(out, expandedValue(protocol.FieldArtifact, o.Artifact))
	}
	for i, ov := range o.Overrides {
		prefix := protocol.ListPath(protocol.FieldOverrides, i)
		if ov.Command != "" {
			out = append(out, expandedValue(protocol.FieldPath(prefix, protocol.FieldCommand), ov.Command))
		}
		if ov.Dockerfile != "" {
			out = append(out, expandedValue(protocol.FieldPath(prefix, protocol.FieldDockerfile), ov.Dockerfile))
		}
		if ov.Context != "" {
			out = append(out, expandedValue(protocol.FieldPath(prefix, protocol.FieldContext), ov.Context))
		}
		out = append(out, expandedMap(protocol.FieldPath(prefix, protocol.FieldContexts), ov.Contexts)...)
		out = append(out, expandedMap(protocol.FieldPath(prefix, protocol.FieldBuildArgs), ov.BuildArgs)...)
	}
	return out
}

// Override 是条件覆盖：匹配时按 key 合并进基础配方。
type Override struct {
	// Match 是匹配条件，键取自 target 的维度（variant / platform / libc / target）。
	// 全部键都匹配才生效。
	Match map[string]string `toml:"match"`
	// Command 覆盖可执行文件。
	Command string `toml:"command,omitempty"`
	// Dockerfile 覆盖 Dockerfile 路径。
	Dockerfile string `toml:"dockerfile,omitempty"`
	// Context 覆盖构建上下文。
	Context string `toml:"context,omitempty"`
	// Contexts 覆盖命名构建上下文（按 key 合并）。
	Contexts map[string]string `toml:"contexts,omitempty"`
	// BuildArgs 覆盖构建参数（按 key 合并）。
	BuildArgs map[string]string `toml:"build_args,omitempty"`
}

// Input 是读入的镜像归档：产物由别处提供，本项目只消费。
type Input struct {
	// ID 是产物名，${artifact.<id>} 用它引用。
	ID string `toml:"id"`
	// Description 说明这个产物是什么（必填）。
	Description string `toml:"description"`
	// From 是归档文件路径（绝对路径，或相对 pipeline 配置文件目录）。
	From string `toml:"from"`
}

// Stages 是纯执行步骤：按 kind 分组的阶段声明。
//
// 每个 kind 一个数组：字段组由类型承载，配置里不会出现「kind 与字段组不一致」
// 这种非法状态——表名就是 kind，没有多余的 kind 字段。
type Stages struct {
	// CNB 是 [[stages.cnb]]：调用 cnb 子命令。
	CNB []CNBStage `toml:"cnb,omitempty"`
	// Script 是 [[stages.script]]：执行仓库内脚本。
	Script []ScriptStage `toml:"script,omitempty"`
	// Shell 是 [[stages.shell]]：自由 argv。
	Shell []ShellStage `toml:"shell,omitempty"`
}

// Stage 是一种阶段（三种 kind 之一）。
type Stage interface {
	// Kind 返回阶段类型。
	Kind() StageKind
	// Common 返回所有 kind 共有的字段。
	Common() StageCommon
	// Expanded 返回该阶段里会被占位符展开的字段。
	//
	// 展开规则由各 kind 自己声明：新增 kind 必须实现它（编译器强制），
	// 不会漏检嵌入的公共字段，也不会把不展开的字面量字段算进来。
	Expanded() []Expanded
	// Validate 校验该 kind 的必填字段；path 是错误信息里的位置前缀。
	Validate(path string) []error
	// isStage 封闭接口：只允许本包实现。
	isStage()
}

// StageCommon 是所有 kind 共有的字段，在 TOML 里与专属字段平铺在同一张表。
type StageCommon struct {
	// Name 是阶段名，全局唯一（与镜像 id 同一命名空间）。
	Name string `toml:"name"`
	// Description 只做说明，不影响执行。
	Description string `toml:"description,omitempty"`
	// Needs 列出前置节点（镜像 id 或步骤名）。
	Needs []string `toml:"needs,omitempty"`
	// PerTarget 为假表示该阶段全局只跑一次（默认每个 target 各跑一次）。
	PerTarget *bool `toml:"per_target,omitempty"`
	// Workdir 是工作目录，相对 pipeline 配置文件所在目录。
	Workdir string `toml:"workdir,omitempty"`
	// Env 是附加到进程的环境变量。
	Env map[string]string `toml:"env,omitempty"`
	// Timeout 是执行超时，如 10m。
	Timeout string `toml:"timeout,omitempty"`
	// ContinueOnError 表示失败后继续。
	ContinueOnError bool `toml:"continueOnError,omitempty"`
}

// ScriptStage 是 [[stages.script]]：执行仓库内脚本。
type ScriptStage struct {
	StageCommon
	// Command 是脚本路径，相对 pipeline 配置文件所在目录。
	Command string `toml:"command"`
	// Args 是传给脚本的位置参数。
	Args []string `toml:"args,omitempty"`
}

// Kind 实现 Stage。
func (s ScriptStage) Kind() StageKind { return KindScript }

// Expanded 实现 Stage：command 与 args 会被展开。
func (s ScriptStage) Expanded() []Expanded {
	out := s.expanded()
	out = append(out, expandedValue(protocol.FieldCommand, s.Command))
	return append(out, expandedList(protocol.FieldArgs, s.Args)...)
}

// Common 实现 Stage。
func (s ScriptStage) Common() StageCommon { return s.StageCommon }

// Validate 实现 Stage。
func (s ScriptStage) Validate(path string) []error {
	if s.Command == "" {
		return []error{&errs.Missing{What: protocol.FieldPath(path, protocol.FieldCommand)}}
	}
	return nil
}

func (s ScriptStage) isStage() {}

// StageCommands 返回 [[stages.cnb]] 允许调用的 cnb 子命令。
//
// 白名单而不是「命令树里存在就算」：stage 里再调 pipeline 就是自己调自己，
// 合法集合必须由协议定义。`internal/cli` 有测试遍历命令树，保证白名单不漂。
func StageCommands() []string {
	return []string{"generate", "buildpack", "materials", "image", "check"}
}

// cnbImageCommand 是 cnb 的 image 子命令。
const cnbImageCommand = "image"

// ImageBuildArgs 返回构建镜像时协议拼在 command 之后的 cnb 参数。
//
// args[0] 同样是 cnb 子命令，必须落在 StageCommands() 白名单内——
// 镜像产出虽然不声明 args，但拼出来的仍然是 cnb 调用。
func ImageBuildArgs() []string { return []string{cnbImageCommand, "build"} }

// ImageSaveArgs 返回导出镜像归档时协议拼在 command 之后的 cnb 参数。
func ImageSaveArgs() []string { return []string{cnbImageCommand, "save"} }

// ValidateOutputCommands 校验协议拼出的 cnb 参数：args[0] 必须在白名单内。
//
// 镜像产出虽然不声明 args，但拼出来的仍是 cnb 调用——子命令同样受白名单约束。
func ValidateOutputCommands() []error {
	var out []error
	for _, args := range [][]string{ImageBuildArgs(), ImageSaveArgs()} {
		if len(args) == 0 || !slices.Contains(StageCommands(), args[0]) {
			out = append(out, &errs.Invalid{
				Field:  "images.outputs.command",
				Value:  strings.Join(args, " "),
				Reason: "cnb subcommand must be one of " + strings.Join(StageCommands(), ", "),
			})
		}
	}
	return out
}

// CNBStage 是 [[stages.cnb]]：调用 cnb 自身的子命令。
type CNBStage struct {
	StageCommon
	// Command 是可执行文件（cnb 二进制）。
	//
	// 含 "/" 视为路径（绝对路径或相对 pipeline 配置文件目录）；不含 "/" 视为
	// PATH 上的命令名。
	Command string `toml:"command"`
	// Args 是参数；args[0] 必须是已知 cnb 子命令。
	Args []string `toml:"args,omitempty"`
}

// Kind 实现 Stage。
func (s CNBStage) Kind() StageKind { return KindCNB }

// Expanded 实现 Stage：command 与 args 会被展开。
func (s CNBStage) Expanded() []Expanded {
	out := s.expanded()
	out = append(out, expandedValue(protocol.FieldCommand, s.Command))
	return append(out, expandedList(protocol.FieldArgs, s.Args)...)
}

// Common 实现 Stage。
func (s CNBStage) Common() StageCommon { return s.StageCommon }

// Validate 实现 Stage。
func (s CNBStage) Validate(path string) []error {
	var out []error
	if s.Command == "" {
		out = append(out, &errs.Missing{What: protocol.FieldPath(path, protocol.FieldCommand)})
	}
	if len(s.Args) == 0 {
		out = append(out, &errs.Missing{What: protocol.FieldPath(path, "args")})
		return out
	}
	if !slices.Contains(StageCommands(), s.Args[0]) {
		out = append(out, &errs.Invalid{
			Field:  protocol.FieldPath(path, protocol.FieldArgs+"[0]"),
			Value:  s.Args[0],
			Reason: "expect one of " + strings.Join(StageCommands(), ", "),
		})
	}
	return out
}

func (s CNBStage) isStage() {}

// ShellStage 是 [[stages.shell]]：执行自由 argv。
type ShellStage struct {
	StageCommon
	// Run 是自由 argv。
	Run []string `toml:"run"`
	// Requires 列出运行前必须存在的文件或目录（相对 pipeline 配置文件所在目录）。
	Requires []string `toml:"requires,omitempty"`
}

// Kind 实现 Stage。
func (s ShellStage) Kind() StageKind { return KindShell }

// Expanded 实现 Stage：run 与 requires 会被展开。
func (s ShellStage) Expanded() []Expanded {
	out := s.expanded()
	out = append(out, expandedList(protocol.FieldRun, s.Run)...)
	return append(out, expandedList(protocol.FieldRequires, s.Requires)...)
}

// Common 实现 Stage。
func (s ShellStage) Common() StageCommon { return s.StageCommon }

// Validate 实现 Stage。
func (s ShellStage) Validate(path string) []error {
	var out []error
	if len(s.Run) == 0 {
		out = append(out, &errs.Missing{What: protocol.FieldPath(path, "run")})
	}
	if len(s.Requires) == 0 {
		out = append(out, &errs.Invalid{
			Field:  protocol.FieldPath(path, "requires"),
			Value:  "empty",
			Reason: "shell stages must list the files they need, otherwise nothing can be checked statically",
		})
	}
	return out
}

func (s ShellStage) isStage() {}

// stageGroup 是一组同 kind 的阶段，名字用于错误路径（stages.cnb）。
type stageGroup struct {
	tag    string
	stages []Stage
}

// groups 返回按 kind 分组的阶段。
func (s Stages) groups() []stageGroup {
	return []stageGroup{
		{"cnb", stagesOf(s.CNB)},
		{"script", stagesOf(s.Script)},
		{"shell", stagesOf(s.Shell)},
	}
}

// All 返回全部阶段；跨 kind 的声明顺序不可比，执行顺序由 needs 决定。
func (s Stages) All() []Stage {
	var out []Stage
	for _, g := range s.groups() {
		out = append(out, g.stages...)
	}
	return out
}

// stagesOf 把某一种 kind 的列表收敛成接口列表。
func stagesOf[T Stage](items []T) []Stage {
	out := make([]Stage, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	return out
}

// DefaultRegistry 是 [images] 未声明 output_registry 时的默认前缀。
const DefaultRegistry = "localhost"

// Validate 校验配置的结构性问题（不涉及文件系统与清单）。
//
// 校验同时补全可推导的默认值（output_registry）：下游 plan / variables
// 读到的永远是补全后的值，不会出现空前缀的镜像引用。
func (f *Config) Validate() []error {
	if f.Images.OutputRegistry == "" {
		f.Images.OutputRegistry = DefaultRegistry
	}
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
	out = append(out, f.validateMaterials()...)
	out = append(out, f.validateUpstreams()...)
	out = append(out, f.validateVariants()...)
	out = append(out, ValidateOutputCommands()...)
	out = append(out, f.validateOutputs()...)
	out = append(out, f.validateInputs()...)
	out = append(out, f.validateStages()...)
	out = append(out, f.validateGraph()...)
	return out
}

const (
	// reasonIDFormat 是 id 语法错误的统一原因。
	reasonIDFormat = "expect lower-case letters, digits and hyphens"
	// dimVariant 是覆盖条件里的变体维度名。
	dimVariant = "variant"
)

// validID 判断 id 是否合法：小写字母/数字开头，只含小写字母、数字与连字符。
func validID(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-' && i > 0:
		default:
			return false
		}
	}
	return true
}

// validateTargets 校验 target 清单。
func (f *Config) validateTargets() []error {
	var out []error
	if len(f.Images.Targets) == 0 {
		return append(out, &errs.Missing{What: FieldTargets})
	}
	seen := map[string]bool{}
	for i, t := range f.Images.Targets {
		path := protocol.ElementPath(FieldTargets, i)
		switch {
		case t.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
		case !validID(t.ID):
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: t.ID, Reason: reasonIDFormat})
		case seen[t.ID]:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: t.ID, Reason: "duplicate target id"})
		default:
			seen[t.ID] = true
		}
		switch t.Platform {
		case "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "platform")})
		default:
			p, err := manifest.ParsePlatform(t.Platform)
			if err != nil {
				out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "platform"), Value: t.Platform, Reason: "expect <os>-<arch>, e.g. linux-amd64"})
			} else if !p.IsLinux() {
				out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "platform"), Value: t.Platform, Reason: "pipeline targets must be linux platforms"})
			}
		}
		if t.Variant == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "variant")})
		}
		if t.Libc == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "libc")})
		} else if t.Libc != LibcGNU && t.Libc != LibcMusl {
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "libc"), Value: t.Libc, Reason: "expect gnu or musl"})
		}
		if t.OutputRegistry != "" {
			out = append(out, validateRegistry(protocol.FieldPath(path, "output_registry"), t.OutputRegistry)...)
		}
		if t.Tag != "" {
			out = append(out, validateTag(protocol.FieldPath(path, "tag"), t.Tag)...)
		}
	}
	return out
}

// validateMaterials 校验 [materials]：平台 key 必须被 target 使用、id 有引用。
//
// 声明一个物料 id 只是为了让 ${asset.<id>.*} 可用；没有任何引用就是死配置。
func (f *Config) validateMaterials() []error {
	platforms := targetPlatforms(f)
	used := materialRefs(f)
	var out []error
	for _, platform := range slices.Sorted(maps.Keys(f.Materials.Use)) {
		path := protocol.FieldPath(FieldMaterialsUse, platform)
		ids := f.Materials.Use[platform]
		if !slices.Contains(platforms, platform) {
			out = append(out, &errs.Invalid{
				Field:  path,
				Value:  platform,
				Reason: "no target uses this platform (targets: " + strings.Join(targetIDs(f), ", ") + ")",
			})
		}
		if len(ids) == 0 {
			out = append(out, &errs.Invalid{Field: path, Value: "empty", Reason: "expect at least one material id"})
		}
		seen := map[string]bool{}
		for i, id := range ids {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			switch {
			case id == "":
				out = append(out, &errs.Missing{What: itemPath})
				continue
			case seen[id]:
				out = append(out, &errs.Invalid{Field: itemPath, Value: id, Reason: "duplicate material id"})
				continue
			}
			seen[id] = true
			if !used[id] {
				out = append(out, &errs.Invalid{
					Field:  itemPath,
					Value:  id,
					Reason: "declared but never referenced as " + protocol.Placeholder(protocol.AssetName(id, "*")),
				})
			}
		}
	}
	return out
}

// validateUpstreams 校验上游镜像声明。
func (f *Config) validateUpstreams() []error {
	var out []error
	seen := map[string]bool{}
	for i, u := range f.Images.Upstreams {
		path := protocol.ElementPath(FieldUpstreams, i)
		switch {
		case u.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
			continue
		case !validID(u.ID):
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: u.ID, Reason: reasonIDFormat})
		case seen[u.ID]:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: u.ID, Reason: "duplicate upstream id"})
		}
		seen[u.ID] = true
		switch {
		case u.MultiArch && u.Image == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "image")})
		case u.MultiArch && len(u.Platforms) > 0:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "platforms"), Value: "set", Reason: "multi_arch upstream must not declare per-platform values"})
		case !u.MultiArch && u.Image != "":
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "image"), Value: u.Image, Reason: "non-multi_arch upstream must declare per-platform values"})
		case !u.MultiArch && len(u.Platforms) == 0:
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "platforms")})
		}
		for _, p := range slices.Sorted(maps.Keys(u.Platforms)) {
			if _, err := manifest.ParsePlatform(p); err != nil {
				out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "platforms."+p), Value: p, Reason: "expect <os>-<arch>, e.g. linux-amd64"})
			}
		}
	}
	return out
}

// validateVariants 校验变体：引用格式、上游存在性、被 target 使用、平台覆盖。
func (f *Config) validateVariants() []error {
	out := f.validateVariantEntries()
	out = append(out, f.validateVariantCoverage()...)
	return out
}

// validateVariantEntries 校验变体声明：id、引用格式、上游存在性、是否被使用。
func (f *Config) validateVariantEntries() []error {
	const (
		refBase = "base"
		refPrep = "prep"
	)
	knownUpstreams := upstreamNames(f)
	hasUpstream := map[string]bool{}
	for _, u := range f.Images.Upstreams {
		if u.ID != "" {
			hasUpstream[u.ID] = true
		}
	}
	usedByTargets := map[string]bool{}
	for _, t := range f.Images.Targets {
		if t.Variant != "" {
			usedByTargets[t.Variant] = true
		}
	}
	var out []error
	seen := map[string]bool{}
	for i, v := range f.Images.Variants {
		path := protocol.ElementPath(FieldVariants, i)
		switch {
		case v.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
			continue
		case !validID(v.ID):
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: v.ID, Reason: reasonIDFormat})
		case seen[v.ID]:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: v.ID, Reason: "duplicate variant id"})
		}
		seen[v.ID] = true
		if !usedByTargets[v.ID] {
			out = append(out, &errs.Invalid{Field: path, Value: v.ID, Reason: "declared but not used by any target"})
		}
		for _, ref := range []struct {
			field string
			value string
		}{{refBase, v.Base}, {refPrep, v.Prep}} {
			if ref.value == "" {
				if ref.field == refBase {
					out = append(out, &errs.Missing{What: protocol.FieldPath(path, ref.field)})
				}
				continue
			}
			id, ok := ParseUpstreamRef(ref.value)
			if !ok {
				out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, ref.field), Value: ref.value, Reason: "expect upstreams.<id>"})
				continue
			}
			if !hasUpstream[id] {
				out = append(out, &errs.NotFound{Kind: FieldUpstreams, Ref: id, Known: knownUpstreams})
			}
		}
	}
	return out
}

// validateVariantCoverage 校验 target 引用的变体存在，且其上游覆盖 target 的平台。
//
// 非 multi_arch 的上游缺平台值时，${variant.base} 会解析成空串；空着进构建
// 比直接报错难查得多。
func (f *Config) validateVariantCoverage() []error {
	var out []error
	for _, t := range f.Images.Targets {
		if t.Variant == "" {
			continue
		}
		v, ok := f.FindVariant(t.Variant)
		if !ok {
			out = append(out, &errs.NotFound{Kind: "variant", Ref: t.Variant, Known: variantNames(f)})
			continue
		}
		for _, ref := range []struct {
			field string
			value string
		}{{"base", v.Base}, {"prep", v.Prep}} {
			if ref.value == "" {
				continue
			}
			u, ok := f.VariantUpstream(ref.value)
			if !ok || u.MultiArch || u.Platforms[t.Platform] != "" {
				continue
			}
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(protocol.ElementPath(FieldUpstreams, f.upstreamIndex(u.ID)), "platforms"),
				Value:  t.Platform,
				Reason: "missing platform for target " + t.ID + " (variant " + t.Variant + " uses upstream " + u.ID + " as " + ref.field + ")",
			})
		}
	}
	return out
}

// validateOutputs 校验产出镜像：身份、配方、产物位置与覆盖条件。
func (f *Config) validateOutputs() []error {
	var out []error
	seen := map[string]bool{}
	for i, o := range f.Images.Outputs {
		path := protocol.ElementPath(FieldOutputs, i)
		switch {
		case o.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
			continue
		case !validID(o.ID):
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: o.ID, Reason: reasonIDFormat})
		case seen[o.ID]:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: o.ID, Reason: "duplicate output id"})
		}
		seen[o.ID] = true
		if o.Description == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "description")})
		}
		if o.Command == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, protocol.FieldCommand)})
		}
		if o.Dockerfile == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, protocol.FieldDockerfile)})
		}
		switch {
		case o.Outdir == "" && o.Artifact != "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, protocol.FieldOutdir)})
		case o.Outdir != "" && o.Artifact == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, protocol.FieldArtifact)})
		}
		if o.Artifact != "" && strings.ContainsAny(o.Artifact, "/\\") {
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(path, protocol.FieldArtifact),
				Value:  o.Artifact,
				Reason: "expect a file name, not a path (the directory is outdir)",
			})
		}
		for j, ov := range o.Overrides {
			out = append(out, f.validateOverride(ov, protocol.FieldPath(protocol.ElementPath(FieldOutputs, i), fmt.Sprintf("overrides[%d]", j)))...)
		}
	}
	return out
}

// validateOverride 校验覆盖条件：维度键合法、取值存在。
func (f *Config) validateOverride(ov Override, path string) []error {
	var out []error
	if len(ov.Match) == 0 {
		out = append(out, &errs.Missing{What: protocol.FieldPath(path, "match")})
		return out
	}
	for _, key := range slices.Sorted(maps.Keys(ov.Match)) {
		value := ov.Match[key]
		switch key {
		case dimVariant:
			if !slices.Contains(variantNames(f), value) {
				out = append(out, &errs.NotFound{Kind: "variant", Ref: value, Known: variantNames(f)})
			}
		case "platform":
			if !slices.Contains(targetPlatforms(f), value) {
				out = append(out, &errs.Invalid{
					Field:  protocol.FieldPath(path, "match."+key),
					Value:  value,
					Reason: "unknown platform (known: " + strings.Join(targetPlatforms(f), ", ") + ")",
				})
			}
		case "libc":
			if value != LibcGNU && value != LibcMusl {
				out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "match."+key), Value: value, Reason: "expect gnu or musl"})
			}
		case "target":
			if _, ok := f.FindTarget(value); !ok {
				out = append(out, &errs.NotFound{Kind: "target", Ref: value, Known: targetIDs(f)})
			}
		default:
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(path, "match."+key),
				Value:  key,
				Reason: "unknown match key (known: libc, platform, target, variant)",
			})
		}
	}
	return out
}

// validateInputs 校验读入的镜像归档。
func (f *Config) validateInputs() []error {
	var out []error
	seen := map[string]bool{}
	for i, in := range f.Images.Inputs {
		path := protocol.ElementPath(FieldInputs, i)
		switch {
		case in.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
			continue
		case !validID(in.ID):
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: in.ID, Reason: reasonIDFormat})
		case seen[in.ID]:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: in.ID, Reason: "duplicate input id"})
		}
		seen[in.ID] = true
		if in.Description == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "description")})
		}
		if in.From == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "from")})
		}
	}
	return out
}

// validateStages 校验步骤：各 kind 的必填字段与全局阶段的占位符限制。
func (f *Config) validateStages() []error {
	var out []error
	for _, g := range f.Stages.groups() {
		for i, st := range g.stages {
			path := protocol.StageKindField(g.tag, i, "")
			out = append(out, st.Validate(path)...)
			out = append(out, validateGlobalPlaceholders(st, path)...)
		}
	}
	return out
}

// validateGraph 校验执行图：节点命名空间唯一、needs 可解析、无环、id 不重叠。
func (f *Config) validateGraph() []error {
	var out []error
	// 节点命名空间：镜像 id 与步骤名共用，重名会让 needs 指错。
	nodes := map[string]string{}
	for i, o := range f.Images.Outputs {
		if o.ID == "" {
			continue
		}
		if prev, ok := nodes[o.ID]; ok {
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(protocol.ElementPath(FieldOutputs, i), "id"),
				Value:  o.ID,
				Reason: "duplicate node name (already used by " + prev + ")",
			})
			continue
		}
		nodes[o.ID] = protocol.ElementPath(FieldOutputs, i)
	}
	for _, g := range f.Stages.groups() {
		for i, st := range g.stages {
			name := st.Common().Name
			if name == "" {
				continue
			}
			if prev, ok := nodes[name]; ok {
				out = append(out, &errs.Invalid{
					Field:  protocol.FieldPath(protocol.StageKindField(g.tag, i, "name"), ""),
					Value:  name,
					Reason: "duplicate node name (already used by " + prev + ")",
				})
				continue
			}
			nodes[name] = protocol.StageKindField(g.tag, i, "")
		}
	}
	// 产出与读入共用占位符命名空间，同名会让 ${artifact.<id>} 有歧义。
	products := map[string]string{}
	for i, o := range f.Images.Outputs {
		if o.ID == "" {
			continue
		}
		products[o.ID] = protocol.ElementPath(FieldOutputs, i)
	}
	for i, in := range f.Images.Inputs {
		if in.ID == "" {
			continue
		}
		if prev, ok := products[in.ID]; ok {
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(protocol.ElementPath(FieldInputs, i), "id"),
				Value:  in.ID,
				Reason: "id is also used by " + prev,
			})
			continue
		}
		products[in.ID] = protocol.ElementPath(FieldInputs, i)
	}
	// needs 必须指向存在的节点。
	known := slices.Sorted(maps.Keys(nodes))
	for _, o := range f.Images.Outputs {
		out = append(out, validateNeeds(o.Needs, nodes, known)...)
	}
	for _, g := range f.Stages.groups() {
		for _, st := range g.stages {
			out = append(out, validateNeeds(st.Common().Needs, nodes, known)...)
		}
	}
	out = append(out, f.validateCycles()...)
	return out
}

// validateNeeds 校验依赖指向的节点存在。
func validateNeeds(needs []string, nodes map[string]string, known []string) []error {
	var out []error
	for _, n := range needs {
		if _, ok := nodes[n]; ok {
			continue
		}
		out = append(out, &errs.NotFound{Kind: "node", Ref: n, Known: known})
	}
	return out
}

// validateCycles 检查依赖图是否有环。
func (f *Config) validateCycles() []error {
	deps := map[string][]string{}
	for _, o := range f.Images.Outputs {
		if o.ID == "" {
			continue
		}
		deps[o.ID] = o.Needs
	}
	for _, g := range f.Stages.groups() {
		for _, st := range g.stages {
			deps[st.Common().Name] = st.Common().Needs
		}
	}
	state := map[string]int{} // 0 未访问，1 在栈上，2 已完成
	var walk func(name string, path []string) []error
	walk = func(name string, path []string) []error {
		switch state[name] {
		case 1:
			return []error{&errs.Invalid{
				Field:  protocol.FieldPath(FieldStages, "needs"),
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
	for _, name := range slices.Sorted(maps.Keys(deps)) {
		out = append(out, walk(name, nil)...)
	}
	return out
}

// validateRegistry 校验产出仓库前缀：host[:port][/path]，不带 scheme。
func validateRegistry(path, value string) []error {
	if strings.Contains(value, "://") {
		return []error{&errs.Invalid{Field: path, Value: value, Reason: "expect host[:port][/path], no scheme"}}
	}
	if strings.HasSuffix(value, "/") {
		return []error{&errs.Invalid{Field: path, Value: value, Reason: "expect host[:port][/path], no trailing slash"}}
	}
	return nil
}

// validateTag 校验 tag：只允许字母数字与 _.-，不含冒号。
func validateTag(path, value string) []error {
	if strings.Contains(value, ":") {
		return []error{&errs.Invalid{Field: path, Value: value, Reason: "expect [A-Za-z0-9_.-]{1,128}, no \":\""}}
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_', r == '.', r == '-':
		default:
			return []error{&errs.Invalid{Field: path, Value: value, Reason: "expect [A-Za-z0-9_.-]{1,128}, no \":\""}}
		}
	}
	if len(value) == 0 || len(value) > 128 {
		return []error{&errs.Invalid{Field: path, Value: value, Reason: "expect [A-Za-z0-9_.-]{1,128}"}}
	}
	return nil
}

// FindTarget 按 id 查找 target。
func (f *Config) FindTarget(id string) (*Target, bool) {
	for i := range f.Images.Targets {
		if f.Images.Targets[i].ID == id {
			return &f.Images.Targets[i], true
		}
	}
	return nil, false
}

// FindOutput 按 id 查找产出镜像。
func (f *Config) FindOutput(id string) (*Output, bool) {
	for i := range f.Images.Outputs {
		if f.Images.Outputs[i].ID == id {
			return &f.Images.Outputs[i], true
		}
	}
	return nil, false
}

// FindInput 按 id 查找读入的归档。
func (f *Config) FindInput(id string) (*Input, bool) {
	for i := range f.Images.Inputs {
		if f.Images.Inputs[i].ID == id {
			return &f.Images.Inputs[i], true
		}
	}
	return nil, false
}

// FindUpstream 按 id 查找上游镜像。
func (f *Config) FindUpstream(id string) (*Upstream, bool) {
	for i := range f.Images.Upstreams {
		if f.Images.Upstreams[i].ID == id {
			return &f.Images.Upstreams[i], true
		}
	}
	return nil, false
}

// FindVariant 按 id 查找变体。
func (f *Config) FindVariant(id string) (*Variant, bool) {
	for i := range f.Images.Variants {
		if f.Images.Variants[i].ID == id {
			return &f.Images.Variants[i], true
		}
	}
	return nil, false
}

// VariantUpstream 解析变体里的上游引用（"upstreams.<id>"）。
func (f *Config) VariantUpstream(ref string) (*Upstream, bool) {
	id, ok := ParseUpstreamRef(ref)
	if !ok {
		return nil, false
	}
	return f.FindUpstream(id)
}

// upstreamIndex 返回上游在数组里的下标，找不到时 -1。
func (f *Config) upstreamIndex(id string) int {
	for i := range f.Images.Upstreams {
		if f.Images.Upstreams[i].ID == id {
			return i
		}
	}
	return -1
}

// materialRefs 收集阶段与产出里引用到的物料 id（${asset.<id>.*}）。
func materialRefs(f *Config) map[string]bool {
	out := map[string]bool{}
	collect := func(refs []Expanded) {
		for _, ref := range refs {
			for _, name := range protocol.PlaceholderNames(ref.Value) {
				id, _, ok := protocol.AssetID(name)
				if !ok {
					continue
				}
				out[id] = true
			}
		}
	}
	for _, st := range f.Stages.All() {
		collect(st.Expanded())
	}
	for _, o := range f.Images.Outputs {
		collect(o.Expanded())
	}
	return out
}

// targetPlatforms 返回 target 用到的全部平台（去重排序）。
func targetPlatforms(f *Config) []string {
	seen := map[string]bool{}
	for _, t := range f.Images.Targets {
		if t.Platform != "" {
			seen[t.Platform] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// targetIDs 返回全部 target id（错误信息用）。
func targetIDs(f *Config) []string { return protocol.IDs(f.Images.Targets) }

// upstreamNames 返回全部上游 id（错误信息用）。
func upstreamNames(f *Config) []string { return protocol.IDs(f.Images.Upstreams) }

// variantNames 返回全部变体 id（错误信息用）。
func variantNames(f *Config) []string { return protocol.IDs(f.Images.Variants) }
