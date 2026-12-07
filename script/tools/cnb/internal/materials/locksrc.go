package materials

import (
	"learn-cnb-paketo/tools/cnb/internal/lock"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// lockSource 返回某平台已锁定的来源信息。
// 未锁定时返回零值，调用方按"尚未固定"处理。
func lockSource(a *manifest.Asset, platform lock.Platform, opts Options) manifest.LockedSource {
	if opts.LockFile != nil {
		if la, ok := opts.LockFile.FindLocked(a.ID, a.Version); ok {
			if src, ok := la.Platform[string(platform)]; ok {
				return src
			}
		}
	}
	return manifest.LockedSource{}
}

// setLock 写入一个平台的锁定条目。
