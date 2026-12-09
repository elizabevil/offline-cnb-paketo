package materials

import "learn-cnb-paketo/tools/cnb/internal/spec/protocol"

// Bundle 布局与标记约定由 protocol 包定义；这里是包内别名。
const (
	// DirArchives holds downloaded archives.
	DirArchives = protocol.DirArchives
	// DirBinaries holds unpacked artifacts.
	DirBinaries = protocol.DirBinaries
	// DirMeta holds unpack markers.
	DirMeta = protocol.DirMeta

	// MarkerSuffix is the legacy unpack marker suffix.
	MarkerSuffix = protocol.MarkerSuffix

	// SyncSuffix is the sync marker (JSON) suffix, distinct from MarkerSuffix.
	SyncSuffix = protocol.SyncSuffix

	// MarkerUnpinned marks an unpacked material without a pinned sha256.
	MarkerUnpinned = "unpinned"

	// OCIToolSkopeo 是 skopeo 工具名。
	OCIToolSkopeo = "skopeo"
	// OCIToolPodman 是 podman 工具名。
	OCIToolPodman = "podman"
)
