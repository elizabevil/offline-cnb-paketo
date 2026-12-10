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
//	${target.*}      当前 target 的平台/架构/变体/libc
//	${upstreams.*}   上游基础镜像（按平台解析）
//	${variant.*}     当前变体的 base/prep（引用 upstreams.<id>）
//	${metadata.name} 资源名
//	${image.registry} 镜像仓库前缀
//	${runtime.*}     解析出的根
//	${runtime.host.*} 宿主（执行器），与目标分离
//	${asset.<id>.*}  物料清单（按 target 平台声明）
//	${output.<id>}   镜像契约条目
//	${artifact.<id>} 镜像的归档路径
func newVars(f *pipeline.Config, lock *manifest.Manifest, opts Options, t pipeline.Target) (vars, error) {
	v := vars{
		values:        map[string]string{},
		target:        t,
		file:          f,
		lock:          lock,
		bundle:        opts.Bundle,
		repo:          opts.Repo,
		validatePaths: opts.ValidatePaths,
	}
	arch := t.Arch()
	v.platformFlag = t.ContainerPlatform()
	entries := []Placeholder{
		{"target.id", t.ID, "targets.id"},
		{"target.platform", t.Platform, "targets.platform"},
		{"target.arch", arch, "derived from target.platform"},
		{"target.variant", t.Variant, "targets.variant"},
		{"target.libc", t.Libc, "targets.libc"},
		{"target.container_platform", v.platformFlag, `derived from target.platform, "/" instead of "-" (for --platform)`},
		{"image.registry", f.Images.Registry, "images.registry"},
		{"metadata.name", f.Metadata.Name, "metadata.name"},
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
	// 上游镜像：按平台解析（multi_arch 直接取 Image）。
	for _, u := range f.Images.Upstreams {
		entries = append(entries, Placeholder{
			"upstreams." + u.ID, u.ImageFor(t.Platform), protocol.FieldPath(protocol.FieldUpstreams, u.ID),
		})
	}
	// 变体占位符按当前 target 的变体解析：${variant.base} / ${variant.prep}。
	// 变体名本身由 ${target.variant} 给出。
	if va, ok := f.FindVariant(t.Variant); ok {
		entries = append(entries,
			Placeholder{"variant.base", upstreamImage(f, va.Base, t), protocol.FieldPath(protocol.FieldVariants, t.Variant+".base")},
			Placeholder{"variant.prep", upstreamImage(f, va.Prep, t), protocol.FieldPath(protocol.FieldVariants, t.Variant+".prep")},
		)
	}
	// 物料：只声明了该平台的 id 才有占位符；版本取清单。
	for _, id := range slices.Sorted(slices.Values(f.Materials.Use[t.Platform])) {
		a, err := lock.FindByID(id)
		if err != nil {
			return vars{}, err
		}
		entries = append(entries,
			Placeholder{protocol.AssetName(id, "version"), a.Version, "assets.toml"},
			Placeholder{protocol.AssetName(id, "path"), protocol.ExtractedDir(v.bundle, t.Platform, a.Dir()), "bundle path"},
		)
		if src, ok := a.Platform[t.Platform]; ok && src.Image != "" {
			entries = append(entries, Placeholder{protocol.AssetName(id, "image"), src.Image, "assets.toml"})
		}
	}
	// 产出与归档。
	for _, im := range f.Images.Contracts {
		entries = append(entries,
			Placeholder{protocol.OutputName(im.ID), imageRefFor(f, t, im.ID), "derived image reference"},
		)
		if im.Artifact != "" {
			name := expandPlain(im.Artifact, t)
			entries = append(entries,
				Placeholder{protocol.ArtifactName(im.ID), protocol.ArtifactPath(v.bundle, t.Platform, name), "derived artifact path"},
			)
		}
	}
	for _, e := range entries {
		v.values[e.Name] = e.Value
	}
	v.entries = entries
	return v, nil
}

// DefaultHostTool 是未声明 stages.host 时的执行器路径。
const DefaultHostTool = "script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"

// hostArch 是宿主架构。它是**执行器**的架构，不是 target 的架构：
// 在 amd64 宿主上驱动 arm64 目标时，这里仍是 amd64。
var hostArch = runtime.GOARCH

// hostPlatform 返回宿主平台标识。
func hostPlatform() string { return "linux-" + hostArch }

// hostTool 返回执行各阶段的 cnb 二进制绝对路径（PRT-004 §3.5）。
func (v vars) hostTool() (string, error) {
	ref := v.file.Stages.Host
	if ref == "" {
		ref = DefaultHostTool
	}
	expanded, err := v.expand(ref)
	if err != nil {
		return "", &errs.Invalid{Field: "stages.host", Value: ref, Reason: err.Error()}
	}
	return filepath.Join(v.repo, expanded), nil
}

// upstreamImage 解析变体里的上游引用（按目标平台）。
func upstreamImage(f *pipeline.Config, ref string, t pipeline.Target) string {
	u, ok := f.VariantUpstream(ref)
	if !ok {
		return ""
	}
	return u.ImageFor(t.Platform)
}

// expandPlain 展开 target 维度的简单占位符（归档名、测试脚本用）。
//
// 其它命名空间的占位符原样保留：这里只负责 target 维度。
func expandPlain(s string, t pipeline.Target) string {
	values := map[string]string{
		"target.variant":  t.Variant,
		"target.id":       t.ID,
		"target.arch":     t.Arch(),
		"target.platform": t.Platform,
		"target.libc":     t.Libc,
	}
	out, err := expandPlaceholders(s, func(name string) (string, bool) {
		value, ok := values[name]
		if !ok {
			// 其它命名空间不归这里管，原样保留。
			return protocol.Placeholder(name), true
		}
		return value, true
	})
	if err != nil {
		return s
	}
	return out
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
			return nil, &errs.Invalid{Field: protocol.StageField(stage, "image.build_args."+name), Value: value, Reason: err.Error()}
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
				return nil, &errs.Invalid{Field: protocol.StageField(stage, "image.variants."+variant+".build_args."+name), Value: value, Reason: err.Error()}
			}
			out[name] = expanded
		}
	}
	return out, nil
}
