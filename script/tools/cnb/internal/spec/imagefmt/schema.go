package imagefmt

// docker-archive 与 OCI layout 的格式字面量：它们是**镜像归档格式协议**的一部分，
// 只在本包维护（不被其它包引用），因此就地收敛即可，不必上提到 protocol。
const (
	// DirBlobs 是归档里的 blob 目录名。
	DirBlobs = "blobs"
	// AlgorithmSHA256 是 blob 目录用的摘要算法名。
	AlgorithmSHA256 = "sha256"
	// DigestPrefixSHA256 是 sha256 摘要字符串的前缀（"sha256:…"）。
	DigestPrefixSHA256 = "sha256:"

	// FileManifestJSON 是 docker-archive 的镜像清单文件名。
	FileManifestJSON = "manifest.json"
	// FileRepositories 是 docker-archive 的仓库索引文件名。
	FileRepositories = "repositories"
	// FileIndexJSON 是 OCI layout 的索引文件名。
	FileIndexJSON = "index.json"
	// FileOCILayout 是 OCI layout 的标记文件内容。
	FileOCILayout = "oci-layout"

	// DockerHubPrefix 是 docker.io 仓库前缀：docker-archive 里读取时要剥掉、
	// 写回时要补上。
	DockerHubPrefix = "docker.io/"
	// DefaultTag 是镜像引用没有 tag 时的默认标签。
	DefaultTag = "latest"

	// FieldImage 是报错时指向镜像选择的字段名。
	FieldImage = "image"
)
