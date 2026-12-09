package plan

import (
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

// PlaceholderPrefix / Suffix 界定占位符边界。
const (
	PlaceholderPrefix = "${"
	PlaceholderSuffix = "}"
)

// vars 保存受控占位符的替换表。
type vars struct {
	replacer *strings.Replacer
	entries  []Placeholder
	// platformFlag 是当前 target 的容器平台（linux/arm64）。
	platformFlag string
	// target 是当前 target。
	target pipeline.Target
	// file 是流水线配置，供解析 output / artifact / asset 引用。
	file *pipeline.File
	// lock 是物料清单。
	lock *manifest.File
	// bundle 是物料目录（绝对）。
	bundle string
	// repo 是仓库根（绝对）。
	repo string
}

// Placeholder is one supported variable and where its value came from.
type Placeholder struct {
	Name   string
	Value  string
	Source string
}

// Table returns the supported placeholders in declaration order.
func (v vars) Table() []Placeholder { return v.entries }

// newVars 构建替换表。
//
// 命名空间见 PRT-004 §5.7：
//
//	${target.*}      当前 target 的平台/架构/变体/libc
//	${base.*}        基础镜像（按平台解析）
//	${variant.*}     变体声明
//	${project.*}     项目标识
//	${runtime.*}     解析出的根
//	${runtime.host.*} 宿主（执行器），与目标分离
//	${asset.<id>.*}  物料清单
//	${output.<id>}   镜像契约条目
//	${artifact.<id>} 镜像的归档路径
func newVars(f *pipeline.File, lock *manifest.File, opts Options, t pipeline.Target) (vars, error) {
	v := vars{
		replacer: strings.NewReplacer(),
		target:   t,
		file:     f,
		lock:     lock,
		bundle:   opts.Bundle,
		repo:     opts.Repo,
	}
	arch := archOf(t.Platform)
	v.platformFlag = strings.Replace(t.Platform, "-", "/", 1)
	entries := []Placeholder{
		{"target.id", t.ID, "project.targets.id"},
		{"target.platform", t.Platform, "project.targets.platform"},
		{"target.arch", arch, "derived from target.platform"},
		{"target.variant", t.Variant, "project.targets.variant"},
		{"target.libc", t.Libc, "project.targets.libc"},
		{"target.container_platform", v.platformFlag, `derived from target.platform, "/" instead of "-" (for --platform)`},
		{"project.registry", f.Project.Registry, "project.registry"},
		{"project.name", f.Metadata.Name, "metadata.name"},
		{"runtime.project", opts.ConfigDir, "pipeline config directory"},
		{"runtime.repo", opts.Repo, "workspace root"},
		{"runtime.materials", opts.Materials, "material manifest directory"},
		{"runtime.bundle", opts.Bundle, "bundle directory"},
	}
	// 宿主维度：执行器与目标分离（PRT-004 §3.5）。
	host := hostPlatform()
	entries = append(entries,
		Placeholder{"runtime.host.os", "linux", "host os"},
		Placeholder{"runtime.host.arch", hostArch, "host arch"},
		Placeholder{"runtime.host.platform", host, "host platform"},
	)
	// 基础镜像与变体。
	for name, b := range f.Base {
		value := b.Image
		if !b.MultiArch {
			value = b.Platforms[t.Platform]
		}
		entries = append(entries, Placeholder{"base." + name, value, "base." + name})
	}
	// 变体占位符按当前 target 的变体解析：${variant.base} / ${variant.prep}。
	// 变体名本身由 ${target.variant} 给出。
	if va, ok := f.FindVariant(t.Variant); ok {
		entries = append(entries,
			Placeholder{"variant.base", resolveBaseRef(f, va.Base, t), "variants." + t.Variant + ".base"},
			Placeholder{"variant.prep", resolveBaseRef(f, va.Prep, t), "variants." + t.Variant + ".prep"},
		)
	}
	// 物料：只声明 id 的才有占位符；版本取清单。
	for _, id := range slices.Sorted(maps.Keys(f.Project.Materials)) {
		a, err := manifest.FindByID(lock, id)
		if err != nil {
			return vars{}, err
		}
		entries = append(entries,
			Placeholder{"asset." + id + ".version", a.Version, "assets.toml"},
			Placeholder{"asset." + id + ".path", filepath.Join(v.bundle, t.Platform, "binaries", a.Dir()), "bundle path"},
		)
		if src, ok := a.Platform[t.Platform]; ok && src.Image != "" {
			entries = append(entries, Placeholder{"asset." + id + ".image", src.Image, "assets.toml"})
		}
	}
	// 产出与归档。
	for _, im := range f.Images {
		entries = append(entries,
			Placeholder{"output." + im.ID, imageRefFor(f, t, im.ID), "derived image reference"},
		)
		if im.Artifact != "" {
			name := expandPlain(im.Artifact, t)
			entries = append(entries,
				Placeholder{"artifact." + im.ID, filepath.Join(v.bundle, t.Platform, "images", name), "derived artifact path"},
			)
		}
	}
	pairs := make([]string, 0, len(entries)*2)
	for _, e := range entries {
		pairs = append(pairs, PlaceholderPrefix+e.Name+PlaceholderSuffix, e.Value)
	}
	v.entries = entries
	v.replacer = strings.NewReplacer(pairs...)
	return v, nil
}

// DefaultHostTool 是未声明 project.host_tool 时的执行器路径。
const DefaultHostTool = "script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"

// hostArch 是宿主架构。它是**执行器**的架构，不是 target 的架构：
// 在 amd64 宿主上驱动 arm64 目标时，这里仍是 amd64。
var hostArch = runtime.GOARCH

// hostPlatform 返回宿主平台标识。
func hostPlatform() string { return "linux-" + hostArch }

// hostTool 返回执行各阶段的 cnb 二进制绝对路径（PRT-004 §3.5）。
func (v vars) hostTool() (string, error) {
	ref := v.file.Project.HostTool
	if ref == "" {
		ref = DefaultHostTool
	}
	expanded, err := v.expand(ref)
	if err != nil {
		return "", &errs.Invalid{Field: "project.host_tool", Value: ref, Reason: err.Error()}
	}
	return filepath.Join(v.repo, expanded), nil
}

// resolveBaseRef 解析变体引用的基础镜像（按平台）。
func resolveBaseRef(f *pipeline.File, name string, t pipeline.Target) string {
	if name == "" {
		return ""
	}
	b, ok := f.FindBase(name)
	if !ok {
		return ""
	}
	if b.MultiArch {
		return b.Image
	}
	return b.Platforms[t.Platform]
}

// expandPlain 展开只含 ${target.variant} 一类简单占位符的字符串。
func expandPlain(s string, t pipeline.Target) string {
	r := strings.NewReplacer(
		PlaceholderPrefix+"target.variant"+PlaceholderSuffix, t.Variant,
		PlaceholderPrefix+"target.id"+PlaceholderSuffix, t.ID,
		PlaceholderPrefix+"target.arch"+PlaceholderSuffix, archOf(t.Platform),
		PlaceholderPrefix+"target.platform"+PlaceholderSuffix, t.Platform,
		PlaceholderPrefix+"target.libc"+PlaceholderSuffix, t.Libc,
	)
	return r.Replace(s)
}

// expand 一次性替换已知占位符；出现未知占位符时报错。
func (v vars) expand(s string) (string, error) {
	out := v.replacer.Replace(s)
	if i := strings.Index(out, PlaceholderPrefix); i >= 0 {
		return "", &errs.Invalid{Field: "placeholder", Value: placeholderAt(out, i), Reason: "unknown placeholder (see `cnb pipeline variables <profile>`)"}
	}
	return out, nil
}

// rawBuildArgs 合并公共与按变体追加的构建参数，保留占位符原文。
//
// 协议要求 A/C 类取值只能来自占位符，所以字面量检测必须看原文而不是展开值。
func (v vars) rawBuildArgs(spec pipeline.ImageStage) map[string]string {
	out := map[string]string{}
	maps.Copy(out, spec.BuildArgs)
	for variant, va := range spec.Variants {
		if variant != v.target.Variant {
			continue
		}
		maps.Copy(out, va.BuildArgs)
	}
	return out
}

// buildArgs 合并公共与按变体追加的构建参数（按 key 合并）。
func (v vars) buildArgs(spec pipeline.ImageStage, stage string) (map[string]string, error) {
	out := map[string]string{}
	for name, value := range spec.BuildArgs {
		expanded, err := v.expand(value)
		if err != nil {
			return nil, &errs.Invalid{Field: "stages[" + stage + "].image.build_args." + name, Value: value, Reason: err.Error()}
		}
		out[name] = expanded
	}
	for variant, va := range spec.Variants {
		if variant != v.target.Variant {
			continue
		}
		for name, value := range va.BuildArgs {
			expanded, err := v.expand(value)
			if err != nil {
				return nil, &errs.Invalid{Field: "stages[" + stage + "].image.variants." + variant + ".build_args." + name, Value: value, Reason: err.Error()}
			}
			out[name] = expanded
		}
	}
	return out, nil
}

// placeholderAt 取出 out[i:] 处的占位符名称，仅用于错误信息。
func placeholderAt(out string, i int) string {
	body := out[i+len(PlaceholderPrefix):]
	name, _, ok := strings.Cut(body, PlaceholderSuffix)
	if !ok {
		return out[i:]
	}
	return PlaceholderPrefix + name + PlaceholderSuffix
}
