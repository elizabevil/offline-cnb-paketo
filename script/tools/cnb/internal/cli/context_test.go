package cli

import (
	"testing"

	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

func TestApplyPipelineOverrides(t *testing.T) {
	prev := opts.registry
	t.Cleanup(func() { opts.registry = prev })

	f := &specpipeline.File{}
	f.Project.Registry = "localhost"

	// 没传 --registry 时保留配置值
	opts.registry = ""
	applyPipelineOverrides(f)
	if f.Project.Registry != "localhost" {
		t.Errorf("registry = %q, want config value", f.Project.Registry)
	}

	// 传了则覆盖
	opts.registry = "registry.example.com"
	applyPipelineOverrides(f)
	if f.Project.Registry != "registry.example.com" {
		t.Errorf("registry = %q, want override", f.Project.Registry)
	}
}
