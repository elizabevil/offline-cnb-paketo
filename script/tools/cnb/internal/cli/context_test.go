package cli

import (
	"testing"

	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

func TestApplyPipelineOverrides(t *testing.T) {
	prev := opts.registry
	t.Cleanup(func() { opts.registry = prev })

	f := &specpipeline.Config{}
	f.Images.Registry = "localhost"

	// no --registry: the config value wins
	opts.registry = ""
	applyPipelineOverrides(f)
	if f.Images.Registry != "localhost" {
		t.Errorf("registry = %q, want config value", f.Images.Registry)
	}

	// explicit --registry overrides
	opts.registry = "registry.example.com"
	applyPipelineOverrides(f)
	if f.Images.Registry != "registry.example.com" {
		t.Errorf("registry = %q, want override", f.Images.Registry)
	}
}
