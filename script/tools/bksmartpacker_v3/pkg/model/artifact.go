package model

import "path"

// ArtifactJSONVersion 是 artifact.json 的协议版本。
const ArtifactJSONVersion = "1.0"

// Artifact JSON 字段名。
const (
	ArtifactFieldBaseImageID  = "base_image_id"
	ArtifactFieldArchitecture = "architecture"
)

// ArtifactProcessDir 是 lifecycle 生成 process symlink 的固定目录。
const ArtifactProcessDir = "/cnb/process"

// ArtifactProcessEntrypoint 生成容器内可直接执行的 process 路径。
func ArtifactProcessEntrypoint(moduleName, processName string) string {
	return path.Join(ArtifactProcessDir, moduleName+"-"+processName)
}

// ArtifactJSON 是 v2 s-mart 的构建映射文件。
type ArtifactJSON struct {
	Version      string                    `json:"version"`
	Runtime      ArtifactRuntime           `json:"runtime"`
	AppArtifacts map[string]ArtifactModule `json:"app_artifacts"`
}

// ArtifactRuntime 描述应用的运行时基础镜像和架构。
type ArtifactRuntime struct {
	BaseImageID  string `json:"base_image_id"`
	Architecture string `json:"architecture"`
}

// ArtifactModule 描述一个模块使用的镜像包与进程入口。
type ArtifactModule struct {
	ImageTar        string              `json:"image_tar"`
	ProcEntrypoints map[string][]string `json:"proc_entrypoints"`
}
