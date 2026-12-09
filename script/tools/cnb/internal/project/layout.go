// Package project 校验两个构建项目的目录结构与镜像契约。
//
// 镜像契约来自 pipeline.toml 的 [[images]] 段（v2 协议），不再有独立的
// docker/variants/*/images.toml 文件。
package project

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

var requiredDirs = []string{"docker/common", variantsDir, "tests/images"}

// Entry 是一个镜像契约条目（带变体）。
type Entry struct {
	// ID 是逻辑镜像 id。
	ID string
	// Component 是逻辑组件。
	Component string
	// Variant 是该条目所属的变体。
	Variant string
	// Mode 是产出模式。
	Mode string
	// Artifact 是归档文件名。
	Artifact string
	// Requires 是额外需要的物料 id。
	Requires []string
	// Tests 是验收脚本。
	Tests []string
}

// Result 是一个项目的检查结果。
type Result struct {
	Entries []Entry
	Errors  []string
}

// Check 校验单个项目。
func Check(dir string) Result {
	var r Result
	checkDirs(&r, dir)
	f := readPipeline(dir)
	if f == nil {
		r.Errors = append(r.Errors, "missing "+pipelineFile)
		return r
	}
	ids := map[string]bool{}
	defaults := map[string][]string{}
	artifacts := map[string][]string{}
	for _, im := range f.Images {
		for _, variant := range variantsOf(f, im.Component) {
			e := Entry{
				ID:        im.ID,
				Component: im.Component,
				Variant:   variant,
				Mode:      im.Mode,
				Artifact:  expandVariant(im.Artifact, variant),
				Requires:  im.Requires,
				Tests:     expandVariants(im.Tests, variant),
			}
			r.checkEntry(e, ids, defaults, artifacts)
		}
	}
	r.checkAggregates(defaults, artifacts)
	return r
}

// expandVariant 展开只含 ${target.variant} 一类简单占位符的字符串。
func expandVariant(s string, variant string) string {
	if s == "" {
		return ""
	}
	r := strings.NewReplacer("${target.variant}", variant, "${variant}", variant)
	return r.Replace(s)
}

// expandVariants 展开列表里每个元素的 ${target.variant} 占位符。
func expandVariants(list []string, variant string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, expandVariant(item, variant))
	}
	return out
}

// variantsOf 返回该 component 在哪些变体下出现。
//
// 契约条目按 component 声明，变体由 target 决定：一个 component 若被
// 多个 target 引用，它在每个变体下都有一个实例。
func variantsOf(f *pipeline.File, component string) []string {
	seen := map[string]bool{}
	for _, t := range f.Project.Targets {
		if !seen[t.Variant] {
			seen[t.Variant] = true
		}
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// readPipeline 读取项目的流水线配置。
func readPipeline(dir string) *pipeline.File {
	data, err := os.ReadFile(filepath.Join(dir, pipelineFile))
	if err != nil {
		return nil
	}
	f, _, err := pipeline.Parse(data)
	if err != nil {
		return nil
	}
	return f
}

func checkDirs(r *Result, dir string) {
	for _, d := range requiredDirs {
		if st, err := os.Stat(filepath.Join(dir, d)); err != nil || !st.IsDir() {
			r.Errors = append(r.Errors, "missing directory: "+d)
		}
	}
}

func (r *Result) checkEntry(e Entry, ids map[string]bool, defaults, artifacts map[string][]string) {
	key := e.ID + "@" + e.Variant
	if e.ID == "" || e.Component == "" {
		r.Errors = append(r.Errors, e.Variant+": entry missing id/component")
		return
	}
	if ids[key] {
		r.Errors = append(r.Errors, "duplicate id: "+key)
	}
	ids[key] = true
	mode := e.Mode
	if mode == "" {
		mode = modeProduce
	}
	if mode != modeProduce && mode != modeConsume {
		r.Errors = append(r.Errors, e.ID+": invalid mode "+mode)
	}
	if e.Artifact != "" {
		artifacts[e.Component] = append(artifacts[e.Component], e.Artifact)
	}
	r.Entries = append(r.Entries, e)
}

func (r *Result) checkAggregates(defaults, artifacts map[string][]string) {
	for comp, variants := range defaults {
		if len(variants) != 1 {
			r.Errors = append(r.Errors, fmt.Sprintf("%s: expected exactly one default, got %v", comp, variants))
		}
	}
	for comp, arts := range artifacts {
		seen := map[string]bool{}
		for _, a := range arts {
			if seen[a] {
				r.Errors = append(r.Errors, comp+": duplicate artifact")
			}
			seen[a] = true
		}
	}
}

// Compare 校验两个项目的组件与变体一致。
func Compare(aName string, a Result, bName string, b Result) []string {
	errors := append([]string{}, prefix(aName, a.Errors)...)
	errors = append(errors, prefix(bName, b.Errors)...)
	am, bm := variants(a.Entries), variants(b.Entries)
	keys := map[string]bool{}
	for k := range am {
		keys[k] = true
	}
	for k := range bm {
		keys[k] = true
	}
	var comps []string
	for k := range keys {
		comps = append(comps, k)
	}
	sort.Strings(comps)
	for _, comp := range comps {
		av, aok := am[comp]
		bv, bok := bm[comp]
		switch {
		case !aok:
			errors = append(errors, fmt.Sprintf("%s: component %s missing in %s", bName, comp, aName))
		case !bok:
			errors = append(errors, fmt.Sprintf("%s: component %s missing in %s", aName, comp, bName))
		case fmt.Sprint(av) != fmt.Sprint(bv):
			errors = append(errors, fmt.Sprintf("%s: variants differ: %v vs %v", comp, av, bv))
		}
	}
	return errors
}

func prefix(name string, errs []string) []string {
	out := make([]string, 0, len(errs))
	for _, e := range errs {
		out = append(out, name+": "+e)
	}
	return out
}

// variants maps component → the variants it appears in.
func variants(entries []Entry) map[string][]string {
	out := map[string][]string{}
	for _, e := range entries {
		out[e.Component] = append(out[e.Component], e.Variant)
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}
