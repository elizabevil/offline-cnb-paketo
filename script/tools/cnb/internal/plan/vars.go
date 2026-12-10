package plan

import (
	"maps"
	"runtime"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// PlaceholderEscape 是转义前缀：$${...} 输出字面量 ${...}，$$ 输出 $。
const PlaceholderEscape = "$$"

// vars 保存受控占位符的替换表。
type vars struct {
	values  map[string]string
	entries []Placeholder
	// platformFlag 是当前 target 的容器平台（linux/arm64）。
	platformFlag string
	// target 是当前 target。
	target pipeline.Target
	// file 是流水线配置，供解析 output / artifact / asset 引用。
	file *pipeline.Config
	// lock 是物料清单。
	lock *manifest.Manifest
	// bundle 是物料目录（绝对）。
	bundle string
	// repo 是仓库根（绝对）。
	repo string
	// configDir 是 pipeline 配置文件所在目录（路径锚点）。
	configDir string
	// validatePaths 为真时 stat 配置声明的路径（check 用）。
	validatePaths bool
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
//	${target.*}         当前 target 的平台/架构/变体/libc/产出仓库/tag
//	${upstreams.<id>}   上游镜像（按平台解析）
//	${variant.*}        当前变体的 base/prep（引用 upstreams.<id>）
//	${metadata.name}    资源名
//	${image.output_registry} 产出仓库前缀（全局默认）
//	${runtime.*}        解析出的根
//	${runtime.host.*}   宿主（执行器），与目标分离
//	${asset.<id>.*}     物料清单（按 target 平台声明）
//	${output.<id>}      产出镜像的引用
//	${artifact.<id>}    归档文件路径（产出侧或读入侧）
func newVars(f *pipeline.Config, lock *manifest.Manifest, opts Options, t pipeline.Target) (vars, error) {
	v := vars{
		values:        map[string]string{},
		target:        t,
		file:          f,
		lock:          lock,
		bundle:        opts.Bundle,
		repo:          opts.Repo,
		configDir:     opts.ConfigDir,
		validatePaths: opts.ValidatePaths,
	}
	arch := t.Arch()
	v.platformFlag = t.ContainerPlatform()
	entries := v.baseEntries(f, t, arch, opts)
	// 先把已知占位符写进表：归档路径本身也可能是占位符（outdir / from）。
	for _, e := range entries {
		v.values[e.Name] = e.Value
	}
	entries = append(entries, v.hostEntries()...)
	entries = append(entries, v.upstreamEntries(f, t)...)
	entries = append(entries, v.variantEntries(f, t)...)
	assets, err := v.assetEntries(f, lock, t)
	if err != nil {
		return vars{}, err
	}
	entries = append(entries, assets...)
	products, err := v.productEntries(f, t)
	if err != nil {
		return vars{}, err
	}
	entries = append(entries, products...)
	for _, e := range entries {
		v.values[e.Name] = e.Value
	}
	v.entries = entries
	return v, nil
}

// baseEntries 返回 target / 资源 / 运行时这些不依赖其它命名空间的占位符。
func (v vars) baseEntries(f *pipeline.Config, t pipeline.Target, arch string, opts Options) []Placeholder {
	return []Placeholder{
		{"target.id", t.ID, "targets.id"},
		{"target.platform", t.Platform, "targets.platform"},
		{"target.arch", arch, "derived from target.platform"},
		{"target.variant", t.Variant, "targets.variant"},
		{"target.libc", t.Libc, "targets.libc"},
		{"target.container_platform", v.platformFlag, `derived from target.platform, "/" instead of "-" (for --platform)`},
		{"target.output_registry", t.Registry(f.Images.OutputRegistry), "targets.output_registry or images.output_registry"},
		{"image.output_registry", f.Images.OutputRegistry, "images.output_registry"},
		{"metadata.name", f.Metadata.Name, "metadata.name"},
		{"runtime.project", opts.ConfigDir, "pipeline config directory"},
		{"runtime.repo", opts.Repo, "workspace root"},
		{"runtime.materials", opts.Materials, "material manifest directory"},
		{"runtime.bundle", opts.Bundle, "bundle directory"},
	}
}

// hostEntries 返回宿主维度占位符（执行器与目标分离，PRT-004 §3.5）。
func (v vars) hostEntries() []Placeholder {
	return []Placeholder{
		{"runtime.host.os", "linux", "host os"},
		{"runtime.host.arch", hostArch, "host arch"},
		{"runtime.host.platform", hostPlatform(), "host platform"},
	}
}

// upstreamEntries 返回上游镜像占位符（按平台解析）。
func (v vars) upstreamEntries(f *pipeline.Config, t pipeline.Target) []Placeholder {
	var out []Placeholder
	for _, u := range f.Images.Upstreams {
		out = append(out, Placeholder{
			"upstreams." + u.ID, u.ImageFor(t.Platform), protocol.FieldPath(protocol.FieldUpstreams, u.ID),
		})
	}
	return out
}

// variantEntries 返回变体占位符：${variant.base} / ${variant.prep}。
//
// 变体名本身由 ${target.variant} 给出。
func (v vars) variantEntries(f *pipeline.Config, t pipeline.Target) []Placeholder {
	va, ok := f.FindVariant(t.Variant)
	if !ok {
		return nil
	}
	return []Placeholder{
		{"variant.base", upstreamImage(f, va.Base, t), protocol.FieldPath(protocol.FieldVariants, t.Variant+".base")},
		{"variant.prep", upstreamImage(f, va.Prep, t), protocol.FieldPath(protocol.FieldVariants, t.Variant+".prep")},
	}
}

// assetEntries 返回该平台声明的物料占位符（版本取清单）。
func (v vars) assetEntries(f *pipeline.Config, lock *manifest.Manifest, t pipeline.Target) ([]Placeholder, error) {
	var out []Placeholder
	for _, id := range slices.Sorted(slices.Values(f.Materials.Use[t.Platform])) {
		a, err := lock.FindByID(id)
		if err != nil {
			return nil, err
		}
		out = append(out,
			Placeholder{protocol.AssetName(id, "version"), a.Version, "assets.toml"},
			Placeholder{protocol.AssetName(id, "path"), protocol.ExtractedDir(v.bundle, t.Platform, a.Dir()), "bundle path"},
		)
		if src, ok := a.Platform[t.Platform]; ok && src.Image != "" {
			out = append(out, Placeholder{protocol.AssetName(id, "image"), src.Image, "assets.toml"})
		}
	}
	return out, nil
}

// productEntries 返回产出镜像引用与归档路径占位符。
func (v vars) productEntries(f *pipeline.Config, t pipeline.Target) ([]Placeholder, error) {
	var out []Placeholder
	for _, o := range f.Images.Outputs {
		out = append(out, Placeholder{protocol.OutputName(o.ID), imageRefFor(f, t, o), "derived image reference"})
	}
	for _, o := range f.Images.Outputs {
		if o.Artifact == "" {
			continue
		}
		path, err := v.artifactPathOf(o)
		if err != nil {
			return nil, err
		}
		out = append(out, Placeholder{protocol.ArtifactName(o.ID), path, "derived artifact path"})
	}
	for _, in := range f.Images.Inputs {
		path, err := v.inputPath(in)
		if err != nil {
			return nil, err
		}
		out = append(out, Placeholder{protocol.ArtifactName(in.ID), path, "images.inputs.from"})
	}
	return out, nil
}

// hostArch 是宿主架构。它是**执行器**的架构，不是 target 的架构：
// 在 amd64 宿主上驱动 arm64 目标时，这里仍是 amd64。
var hostArch = runtime.GOARCH

// hostPlatform 返回宿主平台标识。
func hostPlatform() string { return "linux-" + hostArch }

// upstreamImage 解析变体里的上游引用（按目标平台）。
func upstreamImage(f *pipeline.Config, ref string, t pipeline.Target) string {
	u, ok := f.VariantUpstream(ref)
	if !ok {
		return ""
	}
	return u.ImageFor(t.Platform)
}

// artifactPathOf 返回产出镜像的归档路径：<outdir>/<artifact>。
func (v vars) artifactPathOf(o pipeline.Output) (string, error) {
	dir, err := v.expand(o.Outdir)
	if err != nil {
		return "", &errs.Invalid{Field: protocol.FieldPath(protocol.FieldOutputs, o.ID+".outdir"), Value: o.Outdir, Reason: err.Error()}
	}
	name, err := v.expand(o.Artifact)
	if err != nil {
		return "", &errs.Invalid{Field: protocol.FieldPath(protocol.FieldOutputs, o.ID+".artifact"), Value: o.Artifact, Reason: err.Error()}
	}
	abs, err := absPath(v.configDir, dir)
	if err != nil {
		return "", err
	}
	return protocol.ArtifactPath(abs, name), nil
}

// inputPath 返回读入归档的绝对路径。
func (v vars) inputPath(in pipeline.Input) (string, error) {
	raw, err := v.expand(in.From)
	if err != nil {
		return "", &errs.Invalid{Field: protocol.FieldPath(protocol.FieldInputs, in.ID+".from"), Value: in.From, Reason: err.Error()}
	}
	return absPath(v.configDir, raw)
}

// expand 展开已知占位符；出现未知占位符时报错。
func (v vars) expand(s string) (string, error) {
	return expandPlaceholders(s, func(name string) (string, bool) {
		value, ok := v.values[name]
		return value, ok
	})
}

// expandPlaceholders 扫描 s，把 ${name} 交给 lookup 替换。
//
//   - $${...} 是转义：输出字面量 ${...}，供 shell / 模板里写原生变量
//   - $$ 输出字面量 $
//   - ${name} 由 lookup 决定取值；lookup 返回 false 表示未知占位符，直接报错
//     （留原样会把拼错的占位符带进产物）
func expandPlaceholders(s string, lookup func(name string) (value string, known bool)) (string, error) {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '$' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case '$':
			b.WriteByte('$')
			i++
		case '{':
			rest := s[i+2:]
			end := strings.IndexByte(rest, '}')
			if end < 0 {
				return "", &errs.Invalid{Field: "placeholder", Value: s[i:], Reason: "unclosed placeholder"}
			}
			name := rest[:end]
			value, ok := lookup(name)
			if !ok {
				return "", &errs.Invalid{
					Field:  "placeholder",
					Value:  protocol.Placeholder(name),
					Reason: "unknown placeholder (see `cnb pipeline variables <profile>`; write $" + PlaceholderEscape[1:] + "{...} for a literal)",
				}
			}
			b.WriteString(value)
			i += 2 + end
		default:
			b.WriteByte('$')
		}
	}
	return b.String(), nil
}

// recipe 是某个 target 下生效的产出配方（基础 + 命中的覆盖）。
type recipe struct {
	Command    string
	Dockerfile string
	Context    string
	Contexts   map[string]string
	BuildArgs  map[string]string
}

// recipeFor 计算某个 target 下产出镜像的生效配方。
//
// 覆盖按声明顺序应用：后面的覆盖前面的（同维度时以最后一个为准）。
func recipeFor(v vars, o pipeline.Output) recipe {
	r := recipe{
		Command:    o.Command,
		Dockerfile: o.Dockerfile,
		Context:    o.Context,
		Contexts:   maps.Clone(o.Contexts),
		BuildArgs:  maps.Clone(o.BuildArgs),
	}
	for _, ov := range o.Overrides {
		if !matchOverride(v.target, ov.Match) {
			continue
		}
		if ov.Command != "" {
			r.Command = ov.Command
		}
		if ov.Dockerfile != "" {
			r.Dockerfile = ov.Dockerfile
		}
		if ov.Context != "" {
			r.Context = ov.Context
		}
		if r.Contexts == nil {
			r.Contexts = map[string]string{}
		}
		maps.Copy(r.Contexts, ov.Contexts)
		if r.BuildArgs == nil {
			r.BuildArgs = map[string]string{}
		}
		maps.Copy(r.BuildArgs, ov.BuildArgs)
	}
	return r
}

// matchOverride 判断覆盖条件是否匹配当前 target（全部键都要匹配）。
func matchOverride(t pipeline.Target, match map[string]string) bool {
	for key, want := range match {
		switch key {
		case "variant":
			if t.Variant != want {
				return false
			}
		case "platform":
			if t.Platform != want {
				return false
			}
		case "libc":
			if t.Libc != want {
				return false
			}
		case "target":
			if t.ID != want {
				return false
			}
		default:
			return false
		}
	}
	return len(match) > 0
}

// rawBuildArgs 返回该 target 下生效的构建参数原文（未展开）。
func (v vars) rawBuildArgs(o pipeline.Output) map[string]string {
	return recipeFor(v, o).BuildArgs
}

// buildArgs 返回该 target 下生效的构建参数（已展开）。
func (v vars) buildArgs(o pipeline.Output, field string) (map[string]string, error) {
	raw := recipeFor(v, o).BuildArgs
	out := map[string]string{}
	for name, value := range raw {
		expanded, err := v.expand(value)
		if err != nil {
			return nil, &errs.Invalid{Field: field + ".build_args." + name, Value: value, Reason: err.Error()}
		}
		out[name] = expanded
	}
	return out, nil
}
