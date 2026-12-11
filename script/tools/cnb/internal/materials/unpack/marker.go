// Package unpack extracts material archives into the bundle and maintains the
// markers that record what was written.
package unpack

import (
	"learn-cnb-paketo/tools/cnb/internal/jsonx"
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
	"learn-cnb-paketo/tools/cnb/internal/timefmt"
)

// Marker 记录一次同步的来源与结果。
type Marker struct {
	ID        string            `json:"id"`
	Version   string            `json:"version"`
	Platform  manifest.Platform `json:"platform"`
	SHA256    string            `json:"sha256"`
	Size      int64             `json:"size"`
	SourceURL string            `json:"source_url,omitempty"`
	// Unpack 是解包配置指纹（kind/strip/dir/expect），变化时强制重解包。
	Unpack string `json:"unpack"`
	// Extractor 保留旧字段用于兼容历史 marker。
	Extractor string   `json:"extractor,omitempty"`
	Files     []string `json:"files,omitempty"`
	SyncedAt  string   `json:"synced_at"`
}

// MarkerPath 返回 JSON marker 路径（与 legacy .sha256 区分）。
func markerPath(bundleDir string, platform manifest.Platform, r manifest.AssetRef) string {
	return protocol.MarkerPath(bundleDir, string(platform), r.String())
}

// ReadMarker 读取 marker；不存在时返回 nil。
func ReadMarker(bundleDir string, platform manifest.Platform, r manifest.AssetRef) *Marker {
	data, err := os.ReadFile(markerPath(bundleDir, platform, r))
	if err != nil {
		return nil
	}
	var m Marker
	if err := jsonx.Unmarshal(data, &m); err != nil {
		return nil
	}
	return &m
}

// WriteMarker 写入 marker。
func WriteMarker(bundleDir string, platform manifest.Platform, m Marker) error {
	path := markerPath(bundleDir, platform, manifest.AssetRef{ID: m.ID, Version: m.Version})
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	m.SyncedAt = timefmt.String()
	data, err := jsonx.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// WriteLegacyMarker 同步写旧版 .meta/<ref>.sha256 标记，
// 保持 materials verify 与 sync 的状态判断一致。
func WriteLegacyMarker(bundleDir string, platform manifest.Platform, ref, sha string) error {
	path := protocol.MarkerPath(bundleDir, string(platform), ref)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	value := sha
	if value == "" {
		value = MarkerUnpinned
	}
	return os.WriteFile(path, []byte(value), 0o644)
}

// MarkerUnpinned 是未固定哈希时的占位值。
const MarkerUnpinned = "unpinned"

// Consistent reports whether the marker matches the given hash and unpack rules.
func (m *Marker) Consistent(sha, unpack string) bool {
	return m != nil && m.SHA256 == sha && m.Unpack == unpack
}

// MarkerMatches reports whether the legacy marker matches the locked hash.
func MarkerMatches(bundleDir string, platform manifest.Platform, a *manifest.Asset, want string) bool {
	data, err := os.ReadFile(protocol.MarkerPath(bundleDir, string(platform), a.Ref()))
	if err != nil {
		return false
	}
	recorded := strings.TrimSpace(string(data))
	if want == "" {
		return recorded == MarkerUnpinned
	}
	return recorded == want
}

// HasExpectedFiles 判断清单声明的产物是否齐全。
func HasExpectedFiles(bundleDir string, platform manifest.Platform, a *manifest.Asset) bool {
	base := protocol.BinariesDir(bundleDir, string(platform))
	for _, rel := range a.ExpectedPaths(platform) {
		if !fsutil.Exists(filepath.Join(base, rel)) {
			return false
		}
	}
	return true
}

// IsExtracted reports whether the material is unpacked and complete.
func IsExtracted(bundleDir string, platform manifest.Platform, a *manifest.Asset, want string) bool {
	return MarkerMatches(bundleDir, platform, a, want) && HasExpectedFiles(bundleDir, platform, a)
}
