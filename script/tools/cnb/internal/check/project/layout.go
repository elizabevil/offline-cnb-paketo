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
	// 每个 target 变体都要有对应的 Dockerfile 目录；归档名唯一性由
	// pipeline.Validate 负责（那是协议事实，plan 阶段就要拦住）。
	for _, variant := range variantsOf(f) {
		if st, err := os.Stat(filepath.Join(dir, variantsDir, variant)); err != nil || !st.IsDir() {
			r.Errors = append(r.Errors, "missing directory: "+filepath.Join(variantsDir, variant))
		}
	}
	return r
}

// variantsOf 返回 target 覆盖到的全部变体。
func variantsOf(f *pipeline.Config) []string {
	seen := map[string]bool{}
	for _, t := range f.Images.Targets {
		seen[t.Variant] = true
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// readPipeline 读取项目的流水线配置。
func readPipeline(dir string) *pipeline.Config {
	data, err := os.ReadFile(filepath.Join(dir, pipelineFile))
	if err != nil {
		return nil
	}
	f, err := pipeline.Parse(data)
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
