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
	FieldTargets    = protocol.FieldTargets

	FieldMaterials         = protocol.FieldMaterials
	FieldMaterialsManifest = protocol.FieldMaterialsManifest
	FieldMaterialsUse      = protocol.FieldMaterialsUse

	FieldImages         = protocol.FieldImages
	FieldImagesRegistry = protocol.FieldImagesRegistry
	FieldUpstreams      = protocol.FieldUpstreams
	FieldVariants       = protocol.FieldVariants
	FieldContracts      = protocol.FieldContracts

	FieldStages = protocol.FieldStages
)

// Config 是流水线配置的根结构。
type Config struct {
	APIVersion APIVersion   `toml:"apiVersion"`
	Kind       ResourceKind `toml:"kind"`
	Metadata   Metadata     `toml:"metadata"`
	// Materials 声明物料清单路径，以及每个平台用到的物料 id。
	Materials Materials `toml:"materials"`
	// Images 收集镜像相关的一切：仓库前缀、上游镜像、变体、镜像契约。
	Images Images `toml:"images"`
	Stages Stages `toml:"stages"`
}

// Metadata 是资源元信息。
type Metadata struct {
	// Name 是资源名，同时作为镜像路径的第二段与 ${metadata.name}。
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

// UpstreamRefPrefix 是变体引用上游镜像的前缀：upstreams.<id>。
const UpstreamRefPrefix = "upstreams."

// ParseUpstreamRef 解析 "upstreams.<id>"，返回 id 与是否合法。
func ParseUpstreamRef(ref string) (string, bool) {
	id, ok := strings.CutPrefix(ref, UpstreamRefPrefix)
	if !ok || id == "" || strings.Contains(id, ".") {
		return "", false
	}
	return id, true
}

// Upstream 是一个上游基础镜像。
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

// Images 是镜像段：仓库前缀、上游镜像定义、变体、镜像契约。
type Images struct {
	// Registry 是镜像 tag 的仓库前缀（默认 localhost）。
	Registry string `toml:"registry,omitempty"`
	// Targets 是镜像输出的构建矩阵：显式列出，不做矩阵展开。
	Targets []Target `toml:"targets"`
	// Upstreams 是上游基础镜像定义，按 id 被变体引用。
	Upstreams []Upstream `toml:"upstreams"`
	// Variants 是变体定义，target 通过 id 引用。
	Variants []Variant `toml:"variants"`
	// Contracts 是镜像契约条目。
	Contracts []Image `toml:"contracts"`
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
}

// Arch 返回该 target 的架构（linux-amd64 → amd64）。
func (t Target) Arch() string { return manifest.Platform(t.Platform).Arch() }

// ContainerPlatform 返回容器运行时要求的平台写法（linux-amd64 → linux/amd64）。
//
// 这是平台命名的唯一转换点：协议里一律用 <os>-<arch>，只在拼 --platform 时转换。
func (t Target) ContainerPlatform() string { return strings.Replace(t.Platform, "-", "/", 1) }

// Image 是镜像契约条目（取代 v1 的 docker/variants/*/images.toml）。
type Image struct {
	// ID 是逻辑镜像 id，不含变体。
	ID string `toml:"id"`
	// Description 只做说明，不影响执行；plan 不消费它。
	Description string `toml:"description,omitempty"`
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
	// Host 是执行各阶段的 cnb 二进制路径，相对仓库根。
	//
	// 它是**执行器**，与 target 描述的目标不是一回事：arm64 目标可以由
	// amd64 宿主上的 amd64 二进制驱动。默认取
	// script/bin/cnb-${runtime.host.os}-${runtime.host.arch}。
	Host string `toml:"host,omitempty"`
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

// DefaultRegistry 是 [images] 未声明 registry 时的默认前缀。
const DefaultRegistry = "localhost"

// Validate 校验配置的结构性问题（不涉及文件系统与清单）。
//
// 校验同时补全可推导的默认值（registry）：下游 plan / variables 读到的
// 永远是补全后的值，不会出现空前缀的镜像引用。
func (f *Config) Validate() []error {
	if f.Images.Registry == "" {
		f.Images.Registry = DefaultRegistry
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
	out = append(out, f.validateContracts()...)
	out = append(out, f.validateStages()...)
	out = append(out, f.validateContractStages()...)
	out = append(out, f.validateArtifacts()...)
	return out
}

// reasonIDFormat 是 id 语法错误的统一原因。
const reasonIDFormat = "expect lower-case letters, digits and hyphens"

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
	}
	return out
}

// validateMaterials 校验 [materials]：平台 key 必须被 target 使用、id 有引用。
//
// 声明一个物料 id 只是为了让 ${asset.<id>.*} 可用；没有任何引用就是死配置。
// 平台覆盖由 plan 的占位符展开兜底：某个 target 的平台不在 [materials.use]
// 里时，plan 会报未知占位符。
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

// validateVariants 校验变体：声明本身 + target 引用的覆盖关系。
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

// validateContracts 校验镜像契约条目。
func (f *Config) validateContracts() []error {
	var out []error
	seen := map[string]bool{}
	for i, im := range f.Images.Contracts {
		path := protocol.ElementPath(FieldContracts, i)
		switch {
		case im.ID == "":
			out = append(out, &errs.Missing{What: protocol.FieldPath(path, "id")})
			continue
		case !validID(im.ID):
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: im.ID, Reason: reasonIDFormat})
		case seen[im.ID]:
			out = append(out, &errs.Invalid{Field: protocol.FieldPath(path, "id"), Value: im.ID, Reason: "duplicate contract id"})
		}
		seen[im.ID] = true
	}
	return out
}

// validateContractStages 校验镜像契约与构建阶段的对应关系。
//
// 两条规则：
//  1. [[stages.image]].image 必须命中一个 [[images.contracts]] 条目（否则
//     ${output.*} / ${artifact.*} 会以「未知占位符」的形式报错，指不到字段）；
//  2. [[images.contracts]] 条目必须"有用"：要么被某个 image 阶段构建，要么
//     声明了 artifact（消费方要加载的归档）。两者都没有就是死契约。
func (f *Config) validateContractStages() []error {
	known := map[string]bool{}
	for _, im := range f.Images.Contracts {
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
				Reason: "no contract with this id (known: " + strings.Join(knownIDs, ", ") + ")",
			})
		}
	}
	for i, im := range f.Images.Contracts {
		if im.ID == "" || built[im.ID] || im.Artifact != "" {
			continue
		}
		out = append(out, &errs.Invalid{
			Field:  protocol.ElementPath(FieldContracts, i),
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
	for i, im := range f.Images.Contracts {
		if im.Artifact == "" {
			continue
		}
		path := protocol.FieldPath(protocol.ElementPath(FieldContracts, i), "artifact")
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

// validateStages 校验 stage 的结构与依赖图。
func (f *Config) validateStages() []error {
	all := f.Stages.All()
	if len(all) == 0 {
		return []error{&errs.Missing{What: FieldStages}}
	}
	var out []error
	seen := map[string]bool{}
	targetVariants := map[string]bool{}
	for _, t := range f.Images.Targets {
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
						Reason: "no [[images.targets]] uses this variant (targets: " + strings.Join(targetIDs(f), ", ") + ")",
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

// FindTarget 按 id 查找 target。
func (f *Config) FindTarget(id string) (*Target, bool) {
	for i := range f.Images.Targets {
		if f.Images.Targets[i].ID == id {
			return &f.Images.Targets[i], true
		}
	}
	return nil, false
}

// FindContract 按 id 查找镜像契约条目。
func (f *Config) FindContract(id string) (*Image, bool) {
	for i := range f.Images.Contracts {
		if f.Images.Contracts[i].ID == id {
			return &f.Images.Contracts[i], true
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

// materialRefs 收集阶段里引用到的物料 id（${asset.<id>.*}）。
func materialRefs(f *Config) map[string]bool {
	out := map[string]bool{}
	for _, st := range f.Stages.All() {
		for _, ref := range stagePlaceholders(st) {
			rest, ok := strings.CutPrefix(ref.Name, "asset.")
			if !ok {
				continue
			}
			id, _, _ := strings.Cut(rest, ".")
			out[id] = true
		}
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
func targetIDs(f *Config) []string {
	out := make([]string, 0, len(f.Images.Targets))
	for _, t := range f.Images.Targets {
		out = append(out, t.ID)
	}
	return out
}

// targetVariantNames 返回 target 用到的变体名（错误信息用）。
func targetVariantNames(f *Config) []string {
	seen := map[string]bool{}
	for _, t := range f.Images.Targets {
		seen[t.Variant] = true
	}
	return slices.Sorted(maps.Keys(seen))
}

// upstreamNames 返回全部上游 id（错误信息用）。
func upstreamNames(f *Config) []string {
	out := make([]string, 0, len(f.Images.Upstreams))
	for _, u := range f.Images.Upstreams {
		out = append(out, u.ID)
	}
	slices.Sort(out)
	return out
}

// variantNames 返回全部变体 id（错误信息用）。
func variantNames(f *Config) []string {
	out := make([]string, 0, len(f.Images.Variants))
	for _, v := range f.Images.Variants {
		out = append(out, v.ID)
	}
	slices.Sort(out)
	return out
}

// stageNames 返回全部阶段名（错误信息用）。
func stageNames(stages []Stage) []string {
	out := make([]string, 0, len(stages))
	for _, st := range stages {
		out = append(out, st.Common().Name)
	}
	return out
}
