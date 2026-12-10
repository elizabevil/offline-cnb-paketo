package cli

import (
	"testing"

	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

func TestApplyPipelineOverrides(t *testing.T) {
	prev := opts.registry
	t.Cleanup(func() { opts.registry = prev })

	f := &specpipeline.Config{}
	f.Images.OutputRegistry = "localhost"

	// no --registry: the config value wins
	opts.registry = ""
	applyPipelineOverrides(f)
	if f.Images.OutputRegistry != "localhost" {
		t.Errorf("registry = %q, want config value", f.Images.OutputRegistry)
	}

	// explicit --registry overrides
	opts.registry = "registry.example.com"
	applyPipelineOverrides(f)
	if f.Images.OutputRegistry != "registry.example.com" {
		t.Errorf("registry = %q, want override", f.Images.OutputRegistry)
	}
}
