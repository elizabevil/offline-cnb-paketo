package plan

import (
	"encoding/json"
	"errors"
	"fmt"

	"bksmartpacker/pkg/model"
)

var artifactFieldSetters = map[string]func(*model.ArtifactRuntime, string){
	model.ArtifactFieldBaseImageID:  func(r *model.ArtifactRuntime, v string) { r.BaseImageID = v },
	model.ArtifactFieldArchitecture: func(r *model.ArtifactRuntime, v string) { r.Architecture = v },
}

func applyArtifactOverrides(runtime *model.ArtifactRuntime, overrides map[string]string) error {
	for key, value := range overrides {
		set, ok := artifactFieldSetters[key]
		if !ok {
			return fmt.Errorf("unsupported artifact field %q (allowed: %s, %s)", key, model.ArtifactFieldBaseImageID, model.ArtifactFieldArchitecture)
		}
		set(runtime, value)
	}
	return nil
}

// BuildArtifactJSON 根据构建组生成 artifact.json。
func BuildArtifactJSON(plan *BuildPlan) ([]byte, error) {
	artifact := model.ArtifactJSON{
		Version: model.ArtifactJSONVersion,
		Runtime: model.ArtifactRuntime{
			BaseImageID:  plan.BaseImageID,
			Architecture: plan.Architecture,
		},
		AppArtifacts: map[string]model.ArtifactModule{},
	}
	for _, group := range plan.Groups {
		for _, moduleName := range group.ModuleNames {
			artifact.AppArtifacts[moduleName] = model.ArtifactModule{
				ImageTar:        group.OutputImageTarName,
				ProcEntrypoints: map[string][]string{},
			}
		}
	}
	for moduleName, processes := range plan.ModuleProcesses {
		entry, ok := artifact.AppArtifacts[moduleName]
		if !ok {
			return nil, fmt.Errorf("module %s is not assigned to any build group", moduleName)
		}
		for _, process := range processes {
			entry.ProcEntrypoints[process.Name] = []string{model.ArtifactProcessEntrypoint(moduleName, process.Name)}
		}
		artifact.AppArtifacts[moduleName] = entry
	}
	if err := applyArtifactOverrides(&artifact.Runtime, plan.ArtifactOverrides); err != nil {
		return nil, err
	}
	if len(artifact.AppArtifacts) == 0 {
		return nil, errors.New("no app artifacts generated")
	}
	return json.MarshalIndent(artifact, "", "  ")
}
