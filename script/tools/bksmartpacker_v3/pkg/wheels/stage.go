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

	commonDir = "common"
	pureDir   = "pure"
	abi3Dir   = "abi3"
	wheelExt  = ".whl"
	sdistExts = ".tar.gz|.zip"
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

// Stage 同步分发文件目录到 <cache>/targets/<target>/pymirror/local-<hash>。
// 返回该目录在容器内的路径。
func Stage(cacheHost, cacheContainer, platform, source string) (string, error) {
	target := Target(platform)
	hash, err := contentHash(source)
	if err != nil {
		return "", err
	}
	root := filepath.Join(cacheHost, "targets", target, "pymirror", "local-"+hash)
	if err := os.MkdirAll(root, dirMode); err != nil {
		return "", fmt.Errorf("create wheels cache: %w", err)
	}
	if err := copyDists(source, root); err != nil {
		return "", err
	}
	return path.Join(cacheContainer, "targets", target, "pymirror", "local-"+hash), nil
}

func contentHash(source string) (string, error) {
	files, err := distFiles(source)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no distribution files (.whl/.tar.gz/.zip) in %s", source)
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
		// hash.Hash.Write 不会返回错误。
		_, _ = io.WriteString(sum, filepath.ToSlash(rel)+":"+fileSum+"\n")
	}
	return hex.EncodeToString(sum.Sum(nil))[:HashLength], nil
}

// distFiles 收集可安装的分发文件：wheel 与 sdist。
func distFiles(source string) ([]string, error) {
	var files []string
	err := filepath.Walk(source, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && isDistFile(info.Name()) {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func fileHash(filename string) (string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	// 只读文件关闭失败不影响内容哈希。
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// isDistFile 判断文件是否为可安装的分发文件。
func isDistFile(name string) bool {
	return strings.HasSuffix(name, wheelExt) ||
		strings.HasSuffix(name, ".tar.gz") ||
		strings.HasSuffix(name, ".zip")
}

func copyDists(source, root string) error {
	files, err := distFiles(source)
	if err != nil {
		return err
	}
	for _, file := range files {
		rel, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		dest := filepath.Join(root, distPath(filepath.ToSlash(rel)))
		if err := copyFile(file, dest); err != nil {
			return err
		}
	}
	return nil
}

// distPath 决定分发文件在 local-<hash> 下的落点：
// wheel 按 tag 分类，sdist 无法分类，统一进 flat。
func distPath(rel string) string {
	if !strings.HasSuffix(rel, wheelExt) {
		return path.Join(FlatDir, path.Base(rel))
	}
	return classify(rel)
}

func classify(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) > 1 && (parts[0] == commonDir || parts[0] == FlatDir || cpTag.MatchString(parts[0])) {
		return rel
	}
	name := strings.TrimSuffix(path.Base(rel), ".whl")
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

func copyFile(source, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), dirMode); err != nil {
		return fmt.Errorf("create wheel dir: %w", err)
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	// 只读源文件关闭失败不影响已复制内容。
	defer func() { _ = in.Close() }()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	// 目标文件在写入完成后关闭；调用方通过返回值判断写入结果。
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}
