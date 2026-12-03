// Package wheels 把本地分发目录（wheel 与 sdist）整理到构建缓存的 pymirror 布局。
package wheels

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	// DefaultLibc 是当前 builder 的 libc。
	DefaultLibc = "gnu"
	// HashLength 是 local-<hash> 的长度。
	HashLength = 12

	wheelExt = ".whl"
	dirMode  = 0o775

	// layoutMarker 记录目录使用的布局；manifestFile 记录文件清单。
	// 两者任一不符即重建目录，避免旧布局或半成品混入。
	layoutMarker = ".layout"
	manifestFile = ".manifest"
)

// Target 返回缓存 target 键。
func Target(platform string) string {
	if strings.TrimSpace(platform) == "" {
		return runtime.GOOS + "-" + runtime.GOARCH + "-" + DefaultLibc
	}
	return strings.ReplaceAll(platform, "/", "-") + "-" + DefaultLibc
}

// Stage 把本地分发目录整理到 <cache>/targets/<target>/pymirror/local-<hash>，
// 返回该目录在容器内的路径。
func Stage(cacheHost, cacheContainer, platform, source string) (string, error) {
	target := Target(platform)
	stager := Stager{Source: DirSource{Path: source}, Layout: FlatLayout{}}
	hash, err := stager.Stage(filepath.Join(cacheHost, "targets", target, "pymirror"))
	if err != nil {
		return "", err
	}
	return path.Join(cacheContainer, "targets", target, "pymirror", "local-"+hash), nil
}

// Stager 把来源里的分发文件按布局落到 local-<hash>。
type Stager struct {
	Source Source
	Layout Layout
}

// Stage 计算内容 hash 并落盘到 root/local-<hash>，返回 hash。
// 目录已存在时仍按内容重写，保证半成品可自愈。
func (s Stager) Stage(root string) (string, error) {
	files, err := s.Source.Files()
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no distribution files (.whl/.tar.gz/.zip)")
	}
	hash, err := contentHash(files)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(root, "local-"+hash)
	reuse, err := prepareDest(dest, layoutName(s.Layout), files)
	if err != nil {
		return "", err
	}
	if reuse {
		return hash, nil
	}
	for _, f := range files {
		target := filepath.Join(dest, s.Layout.Path(f.Name))
		if err := copyFile(f, target); err != nil {
			return "", err
		}
	}
	if err := writeManifest(dest, files); err != nil {
		return "", err
	}
	return hash, nil
}

// layoutName 返回布局标识，用于判断目录是否需要重建。
func layoutName(l Layout) string {
	if named, ok := l.(interface{ Name() string }); ok {
		return named.Name()
	}
	return "custom"
}

// prepareDest 判断目录能否直接复用：布局与清单都一致才跳过拷贝。
// 不一致（旧布局、缺清单、文件缺失或大小变化）时整体重建。
func prepareDest(dest, layout string, files []File) (bool, error) {
	if marker, err := os.ReadFile(filepath.Join(dest, layoutMarker)); err == nil {
		if strings.TrimSpace(string(marker)) == layout && manifestMatches(dest, files) {
			return true, nil
		}
	}
	if _, err := os.Stat(dest); err == nil {
		if err := os.RemoveAll(dest); err != nil {
			return false, fmt.Errorf("reset wheels cache: %w", err)
		}
	}
	if err := os.MkdirAll(dest, dirMode); err != nil {
		return false, fmt.Errorf("create wheels cache: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dest, layoutMarker), []byte(layout+"\n"), 0o644); err != nil {
		return false, fmt.Errorf("write layout marker: %w", err)
	}
	return false, nil
}

// manifestMatches 校验清单与实际文件：清单存在、条目一致、每个文件大小相符。
func manifestMatches(dest string, files []File) bool {
	raw, err := os.ReadFile(filepath.Join(dest, manifestFile))
	if err != nil {
		return false
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != len(files) {
		return false
	}
	for i, f := range files {
		if lines[i] != fmt.Sprintf("%s:%d", f.Name, f.Size) {
			return false
		}
		info, err := os.Stat(filepath.Join(dest, f.Name))
		if err != nil || info.Size() != f.Size {
			return false
		}
	}
	return true
}

// writeManifest 记录文件清单，供下次构建判断能否复用。
func writeManifest(dest string, files []File) error {
	var b strings.Builder
	for _, f := range files {
		fmt.Fprintf(&b, "%s:%d\n", f.Name, f.Size)
	}
	if err := os.WriteFile(filepath.Join(dest, manifestFile), []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	return nil
}

// contentHash 对「文件名 + 内容 sha256」求摘要，与目录布局解耦。
func contentHash(files []File) (string, error) {
	sum := sha256.New()
	for _, f := range files {
		h := sha256.New()
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		_, copyErr := io.Copy(h, rc)
		_ = rc.Close()
		if copyErr != nil {
			return "", copyErr
		}
		_, _ = io.WriteString(sum, f.Name+":"+hex.EncodeToString(h.Sum(nil))+"\n")
	}
	return hex.EncodeToString(sum.Sum(nil))[:HashLength], nil
}

func copyFile(f File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), dirMode); err != nil {
		return fmt.Errorf("create wheel dir: %w", err)
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, rc); err != nil {
		return err
	}
	return nil
}
