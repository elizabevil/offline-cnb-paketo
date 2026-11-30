// Package project 校验两个构建项目的目录与 images.toml 结构。
package project

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"learn-cnb-paketo/tools/cnb/internal/spec/images"
)

var requiredDirs = []string{"docker/common", variantsDir, "tests/images"}

// Result 是一个项目的检查结果。
type Result struct {
	Entries []images.Entry
	Errors  []string
}

// Check 校验单个项目。
func Check(dir string) Result {
	var r Result
	checkDirs(&r, dir)
	manifests, _ := filepath.Glob(filepath.Join(dir, variantsDir, "*", imagesFile))
	sort.Strings(manifests)
	if len(manifests) == 0 {
		r.Errors = append(r.Errors, "missing "+variantsDir+"/*/"+imagesFile)
		return r
	}
	ids := map[string]bool{}
	defaults := map[string][]string{}
	artifacts := map[string][]string{}
	for _, manifest := range manifests {
		variant := filepath.Base(filepath.Dir(manifest))
		f, err := images.Read(manifest)
		if err != nil {
			r.Errors = append(r.Errors, err.Error())
			continue
		}
		for _, e := range f.Image {
			e.Variant = variant
			r.checkEntry(manifest, e, ids, defaults, artifacts)
		}
	}
	r.checkAggregates(defaults, artifacts)
	return r
}

func checkDirs(r *Result, dir string) {
	for _, d := range requiredDirs {
		if st, err := os.Stat(filepath.Join(dir, d)); err != nil || !st.IsDir() {
			r.Errors = append(r.Errors, "missing directory: "+d)
		}
	}
}

func (r *Result) checkEntry(manifest string, e images.Entry, ids map[string]bool, defaults, artifacts map[string][]string) {
	if e.ID == "" || e.Component == "" {
		r.Errors = append(r.Errors, e.Variant+": entry missing id/component")
		return
	}
	if ids[e.ID] {
		r.Errors = append(r.Errors, "duplicate id: "+e.ID)
	}
	ids[e.ID] = true
	mode := e.Mode
	if mode == "" {
		mode = modeProduce
	}
	if mode != modeProduce && mode != modeConsume {
		r.Errors = append(r.Errors, e.ID+": invalid mode "+mode)
	}
	if e.Default {
		defaults[e.Component] = append(defaults[e.Component], e.Variant)
	}
	if mode == modeProduce {
		r.checkDockerfile(manifest, e)
	} else {
		if e.Dockerfile != "" {
			r.Errors = append(r.Errors, e.ID+": consume must not set dockerfile")
		}
		if e.Artifact == "" {
			r.Errors = append(r.Errors, e.ID+": consume requires artifact")
		}
	}
	if e.Artifact != "" {
		artifacts[e.Component] = append(artifacts[e.Component], e.Artifact)
	}
	r.Entries = append(r.Entries, e)
}

func (r *Result) checkDockerfile(manifest string, e images.Entry) {
	if e.Dockerfile == "" {
		r.Errors = append(r.Errors, e.ID+": missing dockerfile")
		return
	}
	st, err := os.Stat(filepath.Join(filepath.Dir(manifest), e.Dockerfile))
	if err != nil || st.IsDir() {
		r.Errors = append(r.Errors, e.ID+": missing dockerfile")
	}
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

func variants(entries []images.Entry) map[string][]string {
	out := map[string][]string{}
	for _, e := range entries {
		out[e.Component] = append(out[e.Component], e.Variant)
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}
