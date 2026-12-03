// Package wheels 把本地 wheel 目录整理到构建缓存的 pymirror 布局。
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
	"sort"
	"strings"
)

const (
	// DefaultLibc 是当前 builder 的 libc。
	DefaultLibc = "gnu"
	// HashLength 是 local-<hash> 的长度。
	HashLength = 12
	// FlatDir 是无法分类 wheel 的兜底目录。
	FlatDir = "flat"
)

var cpTag = regexp.MustCompile(`^cp\d{3}t?$`)

// Target 返回缓存 target 键。
func Target(platform string) string {
	if strings.TrimSpace(platform) == "" {
		return runtime.GOOS + "-" + runtime.GOARCH + "-" + DefaultLibc
	}
	return strings.ReplaceAll(platform, "/", "-") + "-" + DefaultLibc
}

// Stage 同步 wheel 目录到 <cache>/targets/<target>/pymirror/local-<hash>。
// 返回该目录在容器内的路径。
func Stage(cacheHost, cacheContainer, platform, source string) (string, error) {
	target := Target(platform)
	hash, err := contentHash(source)
	if err != nil {
		return "", err
	}
	root := filepath.Join(cacheHost, "targets", target, "pymirror", "local-"+hash)
	if err := os.MkdirAll(root, 0o775); err != nil {
		return "", fmt.Errorf("create wheels cache: %w", err)
	}
	if err := copyWheels(source, root); err != nil {
		return "", err
	}
	return path.Join(cacheContainer, "targets", target, "pymirror", "local-"+hash), nil
}

func contentHash(source string) (string, error) {
	files, err := wheelFiles(source)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no wheel files in %s", source)
	}
	sum := sha256.New()
	for _, file := range files {
		rel, err := filepath.Rel(source, file)
		if err != nil {
			return "", err
		}
		fileSum, err := fileHash(file)
		if err != nil {
			return "", err
		}
		_, _ = io.WriteString(sum, filepath.ToSlash(rel)+":"+fileSum+"\n")
	}
	return hex.EncodeToString(sum.Sum(nil))[:HashLength], nil
}

func wheelFiles(source string) ([]string, error) {
	var files []string
	err := filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".whl") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyWheels(source, root string) error {
	files, err := wheelFiles(source)
	if err != nil {
		return err
	}
	for _, file := range files {
		rel, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		dest := filepath.Join(root, classify(filepath.ToSlash(rel)))
		if err := copyFile(file, dest); err != nil {
			return err
		}
	}
	return nil
}

func classify(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) > 1 && (parts[0] == "common" || parts[0] == FlatDir || cpTag.MatchString(parts[0])) {
		return rel
	}
	name := strings.TrimSuffix(path.Base(rel), ".whl")
	fields := strings.Split(name, "-")
	if len(fields) < 5 {
		return path.Join(FlatDir, path.Base(rel))
	}
	pyTag := fields[len(fields)-3]
	abiTag := fields[len(fields)-2]
	platformTag := fields[len(fields)-1]
	switch {
	case (pyTag == "py3" || pyTag == "py2.py3") && abiTag == "none" && platformTag == "any":
		return path.Join("common", "pure", path.Base(rel))
	case abiTag == "abi3":
		return path.Join("common", "abi3", path.Base(rel))
	case cpTag.MatchString(pyTag) && abiTag == pyTag:
		return path.Join(pyTag, path.Base(rel))
	default:
		return path.Join(FlatDir, path.Base(rel))
	}
}

func copyFile(source, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o775); err != nil {
		return fmt.Errorf("create wheel dir: %w", err)
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}
