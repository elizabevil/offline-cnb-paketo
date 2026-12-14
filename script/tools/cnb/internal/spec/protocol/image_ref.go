package protocol

import (
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// Docker Hub 的两种写法：规范主机名与短写法。
//
//   - RegistryDockerHub 是 go-containerregistry 的写法（OCI layout 目录名用它）；
//   - DockerHubName 是 docker / containerd 的写法（镜像名注解用它）。
//
// 两者是同一个仓库，解析时都归到 RegistryDockerHub。
const (
	// RegistryDockerHub 是 Docker Hub 的规范主机名。
	RegistryDockerHub = "index.docker.io"
	// DockerHubName 是 Docker Hub 的短写法。
	DockerHubName = "docker.io"
	// DockerHubPrefix 是短写法加斜杠：用于剥/补前缀。
	DockerHubPrefix = DockerHubName + "/"
	// DefaultTag 是引用没有 tag 时的默认标签。
	DefaultTag = "latest"
)

const (
	// errFieldImage 是镜像引用相关错误的字段名。
	errFieldImage = "image"
	// libraryPrefix 是 Docker Hub 上单段仓库名补齐的前缀（run → library/run）。
	libraryPrefix = "library/"
	// localhostName 是不带点也不带冒号的主机名：OCI 规定它算主机。
	localhostName = "localhost"
)

// ImageRef 是解析后的镜像引用。
type ImageRef struct {
	// Registry 是主机名（含端口）；短名已补成 index.docker.io。
	Registry string
	// Repo 是仓库路径（不含主机）；单段名已补成 library/<name>。
	Repo string
	// Tag 是标签；引用只给 digest 时为空。
	Tag string
	// Digest 是摘要（sha256:<hex>）；可空。
	Digest string
}

// ParseImageRef 解析镜像引用：[registry/]repo[:tag][@digest]。
//
// 短名按 Docker 规则补全：
//
//	run              → index.docker.io/library/run
//	run:1            → index.docker.io/library/run:1
//	team/run         → index.docker.io/team/run
//	localhost/x      → localhost/x
//	localhost:5000/x → localhost:5000/x
//	run@sha256:<d>   → index.docker.io/library/run@sha256:<d>
func ParseImageRef(s string) (ImageRef, error) {
	if strings.TrimSpace(s) == "" {
		return ImageRef{}, invalidRef(s, "empty reference")
	}

	// @digest 后缀
	name, digest := s, ""
	if before, after, ok := strings.CutLast(s, "@"); ok {
		if after == "" {
			return ImageRef{}, invalidRef(s, "empty digest")
		}
		name, digest = before, after
	}

	// :tag 后缀：冒号之后还有 / 就不是 tag（那是主机端口）
	repoPath, tag := name, ""
	if before, after, ok := strings.CutLast(name, ":"); ok && !strings.Contains(after, "/") {
		if after == "" {
			return ImageRef{}, invalidRef(s, "empty tag")
		}
		repoPath, tag = before, after
	}

	if repoPath == "" {
		return ImageRef{}, invalidRef(s, "missing repository")
	}

	// 主机名：首段含 . 或 :，或就是 localhost；否则整段是仓库（Docker Hub）
	registry, repo := "", repoPath
	if first, rest, ok := strings.Cut(repoPath, "/"); ok &&
		(strings.ContainsAny(first, ".:") || first == localhostName) {
		registry, repo = first, rest
	}
	switch registry {
	case "", DockerHubName:
		registry = RegistryDockerHub
		if !strings.Contains(repo, "/") {
			repo = libraryPrefix + repo
		}
	}
	return ImageRef{Registry: registry, Repo: repo, Tag: tag, Digest: digest}, nil
}

// invalidRef 构造镜像引用的错误。
func invalidRef(s, reason string) error {
	return &errs.Invalid{Field: errFieldImage, Value: s, Reason: reason}
}

// Name 返回 registry/repo：index.docker.io/library/run。
func (r ImageRef) Name() string { return r.Registry + "/" + r.Repo }

// DockerName 返回 docker.io 写法的全名：docker.io/library/run。
// containerd 的镜像名注解用它。
func (r ImageRef) DockerName() string {
	if r.Registry == RegistryDockerHub {
		return DockerHubName + "/" + r.Repo
	}
	return r.Registry + "/" + r.Repo
}

// ShortName 返回去掉 Docker Hub 主机名的写法：library/run；
// 其它主机原样保留（localhost:5000/x）。
func (r ImageRef) ShortName() string {
	if r.Registry == RegistryDockerHub || r.Registry == DockerHubName {
		return r.Repo
	}
	return r.Registry + "/" + r.Repo
}
