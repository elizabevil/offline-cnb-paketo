// Package pipeline 定义流水线配置（cnb/v2）的解析与校验。
//
// 与 v1（internal/spec/profile）的关系：v2 是一次破坏性替换，v1 不再解析。
// 规范见 docs/design/base/protocol/PRT-004-pipeline-protocol.md。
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
	// KindImage 构建镜像并产出镜像引用（可选产出归档）。
	KindImage StageKind = "image"
	// KindScript 执行一个仓库内脚本。
	KindScript StageKind = "script"
	// KindCNB 调用 cnb 自身的子命令。
	KindCNB StageKind = "cnb"
	// KindShell 执行自由 argv；必须用 requires 列出要校验的文件。
	KindShell StageKind = "shell"
)

// C 运行库取值（project.targets[].libc）。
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
	FieldProject    = protocol.FieldProject
	FieldTargets    = protocol.FieldTargets
	FieldVariants   = protocol.FieldVariants
	FieldBase       = protocol.FieldBase
	FieldAssets     = protocol.FieldAssets
	FieldImages     = protocol.FieldImages
	FieldStages     = protocol.FieldStages
)

// Config 是流水线配置的根结构。
type Config struct {
	APIVersion APIVersion   `toml:"apiVersion"`
	Kind       ResourceKind `toml:"kind"`
	Metadata   Metadata     `toml:"metadata"`
	Project    Project      `toml:"project"`
	// Base 是基础镜像声明：<名称> → 声明。
	Base map[string]Base `toml:"base"`
	// Variants 是变体声明：<名称> → 声明。
	Variants map[string]Variant `toml:"variants"`
	Images   []Image            `toml:"images"`
	Stages   Stages             `toml:"stages"`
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
}

// Arch 返回该 target 的架构（linux-amd64 → amd64）。
func (t Target) Arch() string { return manifest.ArchOf(manifest.Platform(t.Platform)) }

// ContainerPlatform 返回容器运行时要求的平台写法（linux-amd64 → linux/amd64）。
//
// 这是平台命名的唯一转换点：协议里一律用 <os>-<arch>，只在拼 --platform 时转换。
func (t Target) ContainerPlatform() string { return strings.Replace(t.Platform, "-", "/", 1) }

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
	// Artifact 是归档文件名，只允许 ${target.variant} 占位符；留空表示不产出归档。
	Artifact string `toml:"artifact,omitempty"`
}

// ArtifactFor 返回该条目在指定变体下的归档文件名。
//
// 归档名只允许随变体变化（同一个镜像在不同变体下各有一份 tar），
// 其它占位符由 Validate 拒绝（§4.1）。
func (im Image) ArtifactFor(variant string) string {
	if im.Artifact == "" {
		return ""
	}
	return strings.NewReplacer("${target.variant}", variant).Replace(im.Artifact)
}

// Stages 是按 kind 分组的阶段声明。
//
// 每个 kind 一个数组：字段组由类型承载，配置里不会出现「kind 与字段组不一致」
// 这种非法状态——表名就是 kind，没有多余的 kind 字段。
type Stages struct {
	// Image 是 [[stages.image]]：构建镜像。
	Image []ImageStage `toml:"image,omitempty"`
	// Script 是 [[stages.script]]：执行仓库内脚本。
	Script []ScriptStage `toml:"script,omitempty"`
	// CNB 是 [[stages.cnb]]：调用 cnb 子命令。
	CNB []CNBStage `toml:"cnb,omitempty"`
	// Shell 是 [[stages.shell]]：自由 argv。
	Shell []ShellStage `toml:"shell,omitempty"`
}

// Stage 是一种阶段（四种 kind 之一）。
type Stage interface {
	// Kind 返回阶段类型。
	Kind() StageKind
	// Common 返回所有 kind 共有的字段。
	Common() StageCommon
	// Validate 校验该 kind 的必填字段；path 是错误信息里的位置前缀。
	Validate(path string) []error
	// isStage 封闭接口：只允许本包实现。
	isStage()
}

// StageCommon 是所有 kind 共有的字段，在 TOML 里与专属字段平铺在同一张表。
type StageCommon struct {
	// Name 是阶段名，全局唯一。
	Name string `toml:"name"`
	// Description 只做说明，不影响执行。
	Description string `toml:"description,omitempty"`
	// Needs 列出前置阶段；执行按依赖拓扑排序。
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

// ImageStage 是 [[stages.image]]：构建镜像并产出镜像引用。
type ImageStage struct {
	StageCommon
	// Image 是引用的镜像契约条目 id。
	Image string `toml:"image"`
	// Dockerfile 是 Dockerfile 路径，相对 pipeline 配置文件所在目录。
	Dockerfile string `toml:"dockerfile"`
	// Context 是构建上下文目录，相对 pipeline 配置文件所在目录；留空表示配置目录。
	Context string `toml:"context,omitempty"`
	// Contexts 是命名构建上下文，相对 pipeline 配置文件所在目录。
	Contexts map[string]string `toml:"contexts,omitempty"`
	// BuildArgs 是公共构建参数。
	BuildArgs map[string]string `toml:"build_args,omitempty"`
	// Variants 是按变体追加的构建参数（按 key 合并）。
	Variants map[string]VariantArgs `toml:"variants,omitempty"`
}

// Kind 实现 Stage。
func (s ImageStage) Kind() StageKind { return KindImage }

// Common 实现 Stage。
func (s ImageStage) Common() StageCommon { return s.StageCommon }

// Validate 实现 Stage。
func (s ImageStage) Validate(path string) []error {
	var out []error
	if s.Image == "" {
		out = append(out, &errs.Missing{What: protocol.FieldPath(path, "image")})
	}
	if s.Dockerfile == "" {
		out = append(out, &errs.Missing{What: protocol.FieldPath(path, "dockerfile")})
	}
	return out
}

func (s ImageStage) isStage() {}

// ScriptStage 是 [[stages.script]]：执行仓库内脚本。
type ScriptStage struct {
	StageCommon
	// Script 是脚本路径，相对 pipeline 配置文件所在目录。
	Script string `toml:"script"`
	// Args 是传给脚本的位置参数。
	Args []string `toml:"args,omitempty"`
}

// Kind 实现 Stage。
func (s ScriptStage) Kind() StageKind { return KindScript }

// Common 实现 Stage。
func (s ScriptStage) Common() StageCommon { return s.StageCommon }

// Validate 实现 Stage。
func (s ScriptStage) Validate(path string) []error {
	if s.Script == "" {
		return []error{&errs.Missing{What: protocol.FieldPath(path, "script")}}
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

// CNBStage 是 [[stages.cnb]]：调用 cnb 自身的子命令。
type CNBStage struct {
	StageCommon
	// Command 是 cnb 的子命令名。
	Command string `toml:"command"`
	// Args 是子命令参数。
	Args []string `toml:"args,omitempty"`
}

// Kind 实现 Stage。
func (s CNBStage) Kind() StageKind { return KindCNB }

// Common 实现 Stage。
func (s CNBStage) Common() StageCommon { return s.StageCommon }

// Validate 实现 Stage。
func (s CNBStage) Validate(path string) []error {
	if s.Command == "" {
		return []error{&errs.Missing{What: protocol.FieldPath(path, "command")}}
	}
	if !slices.Contains(StageCommands(), s.Command) {
		return []error{&errs.Invalid{
			Field:  protocol.FieldPath(path, "command"),
			Value:  s.Command,
			Reason: "expect one of " + strings.Join(StageCommands(), ", "),
		}}
	}
	return nil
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

// stageGroup 是一组同 kind 的阶段，名字用于错误路径（stages.image）。
type stageGroup struct {
	tag    string
	stages []Stage
}

// groups 返回按 kind 分组的阶段。
func (s Stages) groups() []stageGroup {
	return []stageGroup{
		{"image", stagesOf(s.Image)},
		{"script", stagesOf(s.Script)},
		{"cnb", stagesOf(s.CNB)},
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

// VariantArgs 是按变体的构建参数追加。
type VariantArgs struct {
	BuildArgs map[string]string `toml:"build_args,omitempty"`
}

// DefaultRegistry 是 [project] 未声明 registry 时的默认前缀。
const DefaultRegistry = "localhost"

// Validate 校验配置的结构性问题（不涉及文件系统与清单）。
//
// 校验同时补全可推导的默认值（目前只有 registry）：下游 plan / variables
// 读到的永远是补全后的值，不会出现空前缀的镜像引用。
func (f *Config) Validate() []error {
	if f.Project.Registry == "" {
		f.Project.Registry = DefaultRegistry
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
	out = append(out, f.validateBases()...)
	out = append(out, f.validateVariants()...)
	out = append(out, f.validateImages()...)
	out = append(out, f.validateStages()...)
	out = append(out, f.validateImageContracts()...)
	out = append(out, f.validateArtifacts()...)
	out = append(out, f.validateMaterials()...)
	return out
}

// validateTargets 校验 target 清单。
func (f *Config) validateTargets() []error {
	var out []error
	if len(f.Project.Targets) == 0 {
		return append(out, &errs.Missing{What: FieldTargets})
	}
	seen := map[string]bool{}
	for i, t := range f.Project.Targets {
		path := protocol.ElementPath(FieldTargets, i)
		switch {
		case t.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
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
	}
	return out
}

// validateBases 校验基础镜像声明。
func (f *Config) validateBases() []error {
	var out []error
	for name, b := range f.Base {
		path := protocol.TablePath(FieldBase, name)
		switch {
		case b.MultiArch && b.Image == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "image")})
		case b.MultiArch && len(b.Platforms) > 0:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "platforms"), Value: "set", Reason: "multi_arch base must not declare per-platform values"})
		case !b.MultiArch && b.Image != "":
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "image"), Value: b.Image, Reason: "non-multi_arch base must declare per-platform values"})
		case !b.MultiArch && len(b.Platforms) == 0:
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "platforms")})
		}
	}
	return out
}

// validateImageContracts 校验镜像契约与构建阶段的对应关系。
//
// 两条规则：
//  1. [[stages.image]].image 必须命中一个 [[images]] 条目（否则 ${output.*} /
//     ${artifact.*} 会在 plan 阶段以「未知占位符」的形式报错，指不到字段）；
//  2. [[images]] 条目必须"有用"：要么被某个 image 阶段构建，要么声明了
//     artifact（消费方要加载的归档）。两者都没有就是死契约。
func (f *Config) validateImageContracts() []error {
	known := map[string]bool{}
	for _, im := range f.Images {
		if im.ID != "" {
			known[im.ID] = true
		}
	}
	knownIDs := slices.Sorted(maps.Keys(known))
	var out []error
	built := map[string]bool{}
	for _, g := range f.Stages.groups() {
		if g.tag != string(KindImage) {
			continue
		}
		for i, st := range g.stages {
			img, ok := st.(ImageStage)
			if !ok || img.Image == "" {
				continue
			}
			built[img.Image] = true
			if known[img.Image] {
				continue
			}
			out = append(out, &errs.Invalid{
				Field:  protocol.StageKindField(string(KindImage), i, "image"),
				Value:  img.Image,
				Reason: "no [[images]] entry with this id (known: " + strings.Join(knownIDs, ", ") + ")",
			})
		}
	}
	for i, im := range f.Images {
		if im.ID == "" || built[im.ID] || im.Artifact != "" {
			continue
		}
		out = append(out, &errs.Invalid{
			Field:  protocol.ElementPath(FieldImages, i),
			Value:  im.ID,
			Reason: "dead contract: no [[stages.image]] builds it and it declares no artifact",
		})
	}
	return out
}

// validateArtifacts 校验归档名：只允许 ${target.variant}，且展开后在项目内唯一。
//
// 所有归档都落在同一个 bundle/<platform>/images/ 下，名字撞了会互相覆盖，
// 而 plan 会为每条产出的契约各生成一个 save 阶段——必须在 Validate 阶段拦住。
func (f *Config) validateArtifacts() []error {
	variants := targetVariantNames(f)
	owner := map[string]string{}
	var out []error
	for i, im := range f.Images {
		if im.Artifact == "" {
			continue
		}
		path := protocol.FieldPath(protocol.ElementPath(FieldImages, i), "artifact")
		for _, ref := range placeholderNames(im.Artifact) {
			if ref != "target.variant" {
				out = append(out, &errs.Invalid{
					Field:  path,
					Value:  im.Artifact,
					Reason: "artifact names may only use ${target.variant} (found " + protocol.Placeholder(ref) + ")",
				})
			}
		}
		for _, variant := range variants {
			name := im.ArtifactFor(variant)
			if prev, ok := owner[name]; ok && prev != im.ID {
				out = append(out, &errs.Invalid{
					Field:  path,
					Value:  name,
					Reason: "duplicate artifact name (also produced by image " + prev + ")",
				})
				continue
			}
			owner[name] = im.ID
		}
	}
	return out
}

// validateMaterials 校验 [project.materials] 声明的物料都被真正引用。
//
// 声明一个物料 id 只是为了让 ${asset.<id>.*} 可用；如果配置里没有任何引用，
// 这条声明就是死配置（例如 runtime-build.sh 删除后遗留的 distroless-static）。
func (f *Config) validateMaterials() []error {
	if len(f.Project.Materials) == 0 {
		return nil
	}
	used := map[string]bool{}
	for _, st := range f.Stages.All() {
		for _, ref := range stagePlaceholders(st) {
			rest, ok := strings.CutPrefix(ref.Name, "asset.")
			if !ok {
				continue
			}
			id, _, _ := strings.Cut(rest, ".")
			used[id] = true
		}
	}
	var out []error
	for _, id := range slices.Sorted(maps.Keys(f.Project.Materials)) {
		if used[id] {
			continue
		}
		out = append(out, &errs.Invalid{
			Field:  "project.materials." + id,
			Value:  id,
			Reason: "declared but never referenced as " + protocol.Placeholder(protocol.AssetName(id, "*")),
		})
	}
	return out
}

// validateVariants 校验变体声明，并检查引用的基础镜像存在。
func (f *Config) validateVariants() []error {
	var out []error
	bases := map[string]bool{}
	for name := range f.Base {
		bases[name] = true
	}
	seen := map[string]bool{}
	for name, v := range f.Variants {
		path := protocol.TablePath(FieldVariants, name)
		seen[name] = true
		if v.Base == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "base")})
		} else if !bases[v.Base] {
			out = append(out, &errs.NotFound{Kind: FieldBase, Ref: v.Base, Known: baseNames(f.Base)})
		}
		if v.Prep != "" && !bases[v.Prep] {
			out = append(out, &errs.NotFound{Kind: FieldBase, Ref: v.Prep, Known: baseNames(f.Base)})
		}
	}
	// target 引用的变体必须已声明；变体引用的 base/prep 必须覆盖该 target 的平台
	for _, t := range f.Project.Targets {
		if t.Variant == "" {
			continue
		}
		if !seen[t.Variant] {
			out = append(out, &errs.NotFound{
				Kind:  "variant",
				Ref:   t.Variant,
				Known: variantNames(f.Variants),
			})
			continue
		}
		v := f.Variants[t.Variant]
		// 变体引用的基础镜像（base / prep）必须覆盖该 target 的平台：
		// 非 multi_arch 的 base 缺平台值时，${variant.base} 会解析成空串，
		// 空着进构建比直接报错难查得多。
		for _, ref := range []struct{ field, name string }{
			{"base", v.Base},
			{"prep", v.Prep},
		} {
			if ref.name == "" {
				continue
			}
			b, ok := f.Base[ref.name]
			if !ok || b.MultiArch || b.Platforms[t.Platform] != "" {
				continue
			}
			out = append(out, &errs.Invalid{
				Field:  protocol.FieldPath(protocol.TablePath(FieldBase, ref.name), "platforms"),
				Value:  t.Platform,
				Reason: "missing platform for target " + t.ID + " (variant " + t.Variant + " uses it as " + ref.field + ")",
			})
		}
	}
	return out
}

// validateImages 校验镜像契约。
func (f *Config) validateImages() []error {
	var out []error
	seen := map[string]bool{}
	for i, im := range f.Images {
		path := protocol.ElementPath(FieldImages, i)
		if im.ID == "" {
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
			continue
		}
		if seen[im.ID] {
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: im.ID, Reason: "duplicate image id"})
		}
		seen[im.ID] = true
	}
	return out
}

// validateStages 校验 stage 的结构与依赖图。
func (f *Config) validateStages() []error {
	all := f.Stages.All()
	if len(all) == 0 {
		return []error{&errs.Missing{What: FieldStages}}
	}
	var out []error
	seen := map[string]bool{}
	targetVariants := map[string]bool{}
	for _, t := range f.Project.Targets {
		targetVariants[t.Variant] = true
	}
	for _, g := range f.Stages.groups() {
		for i, st := range g.stages {
			path := protocol.StageKindField(g.tag, i, "")
			c := st.Common()
			switch {
			case c.Name == "":
				out = append(out, &errs.Missing{What: protocol.FieldPath(path, "name")})
			case seen[c.Name]:
				out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "name"), Value: c.Name, Reason: "duplicate stage name"})
			default:
				seen[c.Name] = true
			}
			out = append(out, st.Validate(path)...)
			out = append(out, validateGlobalPlaceholders(st, path)...)
			// 变体覆盖表的键必须是某个 target 用到的变体，否则这组 build_args
			// 永远不会生效（拼错变体名会静默丢参数）。
			if img, ok := st.(ImageStage); ok {
				for _, name := range slices.Sorted(maps.Keys(img.Variants)) {
					if targetVariants[name] {
						continue
					}
					out = append(out, &errs.Invalid{
						Field:  protocol.FieldPath(path, "variants."+name),
						Value:  name,
						Reason: "no [[project.targets]] uses this variant (targets: " + strings.Join(targetVariantNames(f), ", ") + ")",
					})
				}
			}
		}
	}
	// needs 指向的阶段必须存在
	names := stageNames(all)
	for _, st := range all {
		for _, n := range st.Common().Needs {
			if !seen[n] {
				out = append(out, &errs.NotFound{Kind: "stage", Ref: n, Known: names})
			}
		}
	}
	out = append(out, f.validateCycles()...)
	return out
}

// validateCycles 检查依赖图是否有环。
func (f *Config) validateCycles() []error {
	all := f.Stages.All()
	deps := map[string][]string{}
	for _, st := range all {
		c := st.Common()
		deps[c.Name] = c.Needs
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
	for _, st := range all {
		out = append(out, walk(st.Common().Name, nil)...)
	}
	return out
}

// FindImage 按 id 查找镜像契约条目。
func (f *Config) FindImage(id string) (*Image, bool) {
	for i := range f.Images {
		if f.Images[i].ID == id {
			return &f.Images[i], true
		}
	}
	return nil, false
}

// FindBase 按名字查找基础镜像声明。
func (f *Config) FindBase(name string) (*Base, bool) {
	b, ok := f.Base[name]
	return &b, ok
}

// FindVariant 按名字查找变体声明。
func (f *Config) FindVariant(name string) (*Variant, bool) {
	v, ok := f.Variants[name]
	return &v, ok
}

// FindTarget 按 id 查找 target。
func (f *Config) FindTarget(id string) (*Target, bool) {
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

// targetVariantNames 返回 target 用到的变体名（错误信息用）。
func targetVariantNames(f *Config) []string {
	seen := map[string]bool{}
	for _, t := range f.Project.Targets {
		seen[t.Variant] = true
	}
	return slices.Sorted(maps.Keys(seen))
}

// stageNames 返回全部阶段名（错误信息用）。
func stageNames(stages []Stage) []string {
	out := make([]string, 0, len(stages))
	for _, st := range stages {
		out = append(out, st.Common().Name)
	}
	return out
}
