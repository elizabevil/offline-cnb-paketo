package lifecycle

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Buildpack 是 buildpack.toml 的结构化表示（只含我们消费的字段）。
type Buildpack struct {
	API             string   `toml:"api"`
	BuildpackInfo   Info     `toml:"buildpack"`
	Order           []Group  `toml:"order"`
	MetadataSection Metadata `toml:"metadata"`
}

// Info 是 [buildpack] 段。
type Info struct {
	ID          string   `toml:"id"`
	Name        string   `toml:"name"`
	Version     string   `toml:"version"`
	Homepage    string   `toml:"homepage,omitempty"`
	SBOMFormats []string `toml:"sbom-formats,omitempty"`
}

// Metadata 是 [metadata] 段（只关心依赖声明）。
type Metadata struct {
	Dependencies []Dependency `toml:"dependencies"`
}

// Dependency 是一条依赖声明。
type Dependency struct {
	Name    string `toml:"name,omitempty"`
	Version string `toml:"version,omitempty"`
}

// ParseBuildpack 解析 buildpack.toml。
func ParseBuildpack(data []byte) (*Buildpack, error) {
	var bp Buildpack
	if err := toml.Unmarshal(data, &bp); err != nil {
		return nil, err
	}
	return &bp, nil
}

// ReadBuildpack 读取并解析 buildpack.toml，同时校验身份字段。
//
// 返回的错误可用 errors.Is(err, fs.ErrNotExist) 判断"文件不存在"。
func ReadBuildpack(path string) (*Buildpack, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bp, err := ParseBuildpack(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if bp.ID() == "" || bp.Version() == "" {
		return nil, fmt.Errorf("%s: buildpack.id/version required", path)
	}
	return bp, nil
}

// ID 返回 buildpack 的 id。
func (b *Buildpack) ID() string { return b.BuildpackInfo.ID }

// Version 返回 buildpack 的版本。
func (b *Buildpack) Version() string { return b.BuildpackInfo.Version }

// NotExist 报告 err 是否是"文件不存在"。
//
// 调用方常把缺失的 buildpack.toml 当作"跳过"，这里统一判断方式（包装过的
// 错误也能识别）。
func NotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }
