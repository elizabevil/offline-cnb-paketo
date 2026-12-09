// Package workspace 解析仓库根、物料清单与 bundle 目录等运行期路径。
package workspace

import (
	"os"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// 环境变量与默认值。
const (
	EnvRepoRoot    = protocol.RepoRoot
	EnvLockFile    = protocol.LockFile
	EnvRootMarkers = protocol.RootMarkers

	DefaultManifestName = manifest.DefaultManifestName
	DefaultLockName     = manifest.DefaultLockName
	DefaultBundle       = manifest.DefaultBundle

	PlatformAMD64 = manifest.PlatformAMD64
	PlatformARM64 = manifest.PlatformARM64
)

// Options 是调用方显式指定的覆盖项。
type Options struct {
	Repo         string
	ManifestPath string
	Bundle       string
	Platform     manifest.Platform
}

// Context 是一次命令执行所需的路径上下文。
type Context struct {
	Root string
	// ManifestPath 是物料清单（assets.toml）。
	ManifestPath string
	// Manifest 是物料清单的内容。
	Manifest *manifest.Manifest
	// LockPath 是生成的 assets.manifest.toml。
	LockPath string
	// Lock 是已解析的校验信息（可能为空锁）。
	Lock *manifest.Lock
	// ManifestHash 是当前清单的指纹，用于 lock 漂移检测。
	ManifestHash string
	Bundle       string
	Platform     manifest.Platform
}

// Open 解析路径并加载物料清单。
func Open(o Options) (Context, error) {
	root, err := resolveRepo(o.Repo)
	if err != nil {
		// An explicit lock path makes the project root optional: fall back to
		// the directory holding the manifest so any layout works.
		if o.ManifestPath == "" {
			return Context{}, err
		}
		abs, absErr := filepath.Abs(o.ManifestPath)
		if absErr != nil {
			return Context{}, err
		}
		root = filepath.Dir(abs)
	}
	manifestPath := resolveManifest(o.ManifestPath, root)
	l, err := manifest.Load(manifestPath)
	if err != nil {
		return Context{}, err
	}
	// 平台必须显式给出（--platform）：不按宿主机默认，避免"在 linux 上跑就是
	// linux-amd64"这种隐式假设。需要平台的命令用 Context.RequirePlatform 报错。
	platform := o.Platform
	bundleDir := o.Bundle
	if bundleDir == "" {
		bundleDir = l.BundleDir(filepath.Dir(manifestPath))
	}
	lockFilePath := filepath.Join(filepath.Dir(manifestPath), DefaultLockName)
	lf, err := manifest.LoadLockFile(lockFilePath)
	if err != nil {
		return Context{}, err
	}
	manifestHash, err := manifest.Hash(l)
	if err != nil {
		return Context{}, err
	}
	return Context{
		Root: root, ManifestPath: manifestPath, Manifest: l,
		LockPath: lockFilePath, Lock: lf, ManifestHash: manifestHash,
		Bundle: bundleDir, Platform: platform,
	}, nil
}

// RequirePlatform 返回调用方显式指定的目标平台。
//
// 不提供宿主平台默认值：物料按平台分包，猜错平台会静默校验/暂存错文件，
// 所以缺省时直接报错，让调用方显式给 --platform。
func (c Context) RequirePlatform() (manifest.Platform, error) {
	if c.Platform == "" {
		return "", &errs.Missing{What: "--platform (linux-amd64 | linux-arm64)"}
	}
	// 只接受 <os>-<arch> 写法；linux/amd64、裸架构之类在入口就拒绝，
	// 不让错误写法流到 bundle 路径或容器运行时。
	return manifest.ParsePlatform(string(c.Platform))
}

// Resolve returns the project root: explicit path, CNB_REPO_ROOT, a current
// directory holding a manifest, then marker-file discovery.
func Resolve(explicit string) (string, error) { return resolveRepo(explicit) }

// resolveManifest returns the manifest path: flag > env > ./assets.toml.
func resolveManifest(explicit, root string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv(EnvLockFile); env != "" {
		return env
	}
	if wd, err := os.Getwd(); err == nil {
		if cand := filepath.Join(wd, DefaultManifestName); fsutil.Exists(cand) {
			return cand
		}
	}
	return filepath.Join(root, DefaultManifestName)
}

// resolveRepo 解析仓库根：显式参数 > 环境变量 > 标记文件定位。// resolveRepo 解析仓库根：显式参数 > 环境变量 > 标记文件定位。
func resolveRepo(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	if env := os.Getenv(EnvRepoRoot); env != "" {
		return filepath.Abs(env)
	}
	// A directory holding a manifest is a project root: the tool may run
	// outside the repository against an arbitrary tree.
	if wd, err := os.Getwd(); err == nil {
		if fsutil.Exists(filepath.Join(wd, DefaultManifestName)) {
			return wd, nil
		}
	}
	if root, err := FindFromExecutable(); err == nil {
		return root, nil
	}
	root, err := FindFromWorkingDir()
	if err != nil {
		return "", errs.Wrap("locate repo root", err)
	}
	return root, nil
}

// ProfilePath returns <root>/project/<name>/pipeline.toml.
//
// Each project keeps its pipeline config next to its files, so a project
// directory is self-contained and can be copied as a whole.
func ProfilePath(root, configDir, name string) string {
	if configDir == "" {
		configDir = "project"
	}
	return filepath.Join(root, configDir, name, "pipeline.toml")
}

// UserProfilePath 把 name 或路径统一成配置文件路径。
func UserProfilePath(root, configDir, name string) string {
	if strings.HasSuffix(name, ".toml") || strings.ContainsRune(name, '/') {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(root, name)
	}
	return ProfilePath(root, configDir, name)
}
