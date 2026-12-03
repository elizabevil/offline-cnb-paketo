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
	"regexp"
	"runtime"
	"strings"
)

const (
	// DefaultLibc 是当前 builder 的 libc。
	DefaultLibc = "gnu"
	// HashLength 是 local-<hash> 的长度。
	HashLength = 12
	// FlatDir 是无法分类的分发文件的兜底目录。
	FlatDir = "flat"

	commonDir = "common"
	pureDir   = "pure"
	abi3Dir   = "abi3"
	wheelExt  = ".whl"
	dirMode   = 0o775

	wheelMinFields = 5
	py3Tag         = "py3"
	py2py3Tag      = "py2.py3"
	noneTag        = "none"
	anyTag         = "any"
)

var cpTag = regexp.MustCompile(`^cp\d{3}t?$`)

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
	stager := Stager{Source: DirSource{Path: source}, Layout: ClassifiedLayout{}}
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
	if err := os.MkdirAll(dest, dirMode); err != nil {
		return "", fmt.Errorf("create wheels cache: %w", err)
	}
	for _, f := range files {
		target := filepath.Join(dest, s.Layout.Path(f.Name))
		if err := copyFile(f, target); err != nil {
			return "", err
		}
	}
	return hash, nil
}

// contentHash 对「相对路径 + 内容 sha256」求摘要，与目录布局解耦。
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

func classify(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) > 1 && (parts[0] == commonDir || parts[0] == FlatDir || cpTag.MatchString(parts[0])) {
		return rel
	}
	name := strings.TrimSuffix(path.Base(rel), wheelExt)
	fields := strings.Split(name, "-")
	if len(fields) < wheelMinFields {
		return path.Join(FlatDir, path.Base(rel))
	}
	pyTag := fields[len(fields)-3]
	abiTag := fields[len(fields)-2]
	platformTag := fields[len(fields)-1]
	switch {
	case (pyTag == py3Tag || pyTag == py2py3Tag) && abiTag == noneTag && platformTag == anyTag:
		return path.Join(commonDir, pureDir, path.Base(rel))
	case abiTag == "abi3":
		return path.Join(commonDir, abi3Dir, path.Base(rel))
	case cpTag.MatchString(pyTag) && abiTag == pyTag:
		return path.Join(pyTag, path.Base(rel))
	default:
		return path.Join(FlatDir, path.Base(rel))
	}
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
