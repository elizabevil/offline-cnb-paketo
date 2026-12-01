package container

// 挂载类型。
const (
	// MountTypeBind 是宿主机目录挂载。
	MountTypeBind = "bind"
	// MountTypeVolume 是命名卷挂载。
	MountTypeVolume = "volume"
)

// 镜像归档格式（podman/docker 通用）。
const (
	// FormatOCIArchive 是 OCI 单文件归档。
	FormatOCIArchive = "oci-archive"
	// FormatDockerArchive 是 Docker 兼容归档。
	FormatDockerArchive = "docker-archive"
)
