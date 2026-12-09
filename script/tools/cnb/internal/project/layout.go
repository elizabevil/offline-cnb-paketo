// Package project 校验构建项目的目录结构与镜像契约。
//
// 镜像契约来自 pipeline.toml 的 [[images]] 段（v2 协议），不再有独立的
// docker/variants/*/images.toml 文件。
//
// 这里只做项目级检查：目录结构与「同一项目内归档名唯一」。字段级校验
// （id 唯一、引用存在、物料声明等）由 pipeline.Validate 负责，不重复实现。
package project

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

var requiredDirs = []string{"docker/common", variantsDir, "tests/images"}

// Result 是一个项目的检查结果。
type Result struct {
	Errors []string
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
	// 归档都落在同一个 bundle/<platform>/images/ 下，名字撞了会互相覆盖，
	// 所以按「项目内唯一」检查（跨变体展开后再比）。
	seen := map[string]bool{}
	for _, variant := range variantsOf(f) {
		for _, im := range f.Images {
			name := expandVariant(im.Artifact, variant)
			if name == "" {
				continue
			}
			if seen[name] {
				r.Errors = append(r.Errors, "duplicate artifact: "+name)
			}
			seen[name] = true
		}
	}
	return r
}

// variantsOf 返回 target 覆盖到的全部变体。
func variantsOf(f *pipeline.File) []string {
	seen := map[string]bool{}
	for _, t := range f.Project.Targets {
		seen[t.Variant] = true
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// expandVariant 展开归档名里的变体占位符。
func expandVariant(s, variant string) string {
	return strings.NewReplacer("${target.variant}", variant, "${variant}", variant).Replace(s)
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
