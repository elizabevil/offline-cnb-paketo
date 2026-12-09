package materials

import (
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"

	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// Suggestions 反推本地归档的 sha256（不写回 lock）。
func Suggestions(l *manifest.Manifest, bundleDir string, platform manifest.Platform, ids []string) ([]Suggestion, error) {
	if !manifest.KnownPlatforms[string(platform)] {
		return nil, fmt.Errorf("unsupported platform: %s", platform)
	}
	assets, err := l.Select(ids)
	if err != nil {
		return nil, err
	}

	out := make([]Suggestion, 0, len(assets))
	for i := range assets {
		a := &assets[i]
		m := Material{Asset: a, Opts: Options{BundleDir: bundleDir, Platform: platform}}
		archive := m.ArchivePath()
		sum, err := fsutil.SHA256(archive)
		if err != nil {
			continue // 归档缺失时跳过，由调用方统一提示
		}
		out = append(out, Suggestion{Ref: a.Ref(), Platform: platform, SHA256: sum})
	}
	return out, nil
}
