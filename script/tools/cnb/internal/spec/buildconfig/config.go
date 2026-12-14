// Package buildconfig 解析 build-vars.toml。
package buildconfig

import (
	"bytes"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// SchemaVersion 是 build-vars.toml 的当前格式版本。
const SchemaVersion = 2

// owner 取值：谁定义了这个名字的语义（不是谁实现了它）。
const (
	// OwnerPaketoOfficial 是官方 Paketo buildpack 定义的变量。
	OwnerPaketoOfficial = "paketo-official"
	// OwnerPaketoOffline 是我们离线 buildpack 自建的变量（常借用 BP_ 前缀）。
	OwnerPaketoOffline = "paketo-offline"
	// OwnerCNBSpec 是 CNB 规范定义的平台契约变量。
	OwnerCNBSpec = "cnb-spec"
	// OwnerCNBOffline 是我们 cnb 工具自建的变量。
	OwnerCNBOffline = "cnb-offline"
	// OwnerTool 是第三方工具原生变量（uv / pip / npm / fnm / go）。
	OwnerTool = "tool"
	// OwnerStandard 是生态通例，不属于某个工具。
	OwnerStandard = "standard"
	// OwnerBKPlatform 是 BK 平台私有变量（buildpack 读取，平台注入）。
	OwnerBKPlatform = "bk-platform"
)

// readers 里的特殊值（其余是 buildpacks/paketo/ 下的目录名）。
const (
	// ReaderAll 表示所有 buildpack 通用。
	ReaderAll = "all"
	// ReaderCNB 表示 cnb 本工具读取。
	ReaderCNB = "cnb"
	// ReaderLifecycle 表示 CNB lifecycle 读取。
	ReaderLifecycle = "lifecycle"
)

// Var 是一条构建期变量登记。
type Var struct {
	Name        string   `toml:"name"`
	Description string   `toml:"description"`
	Owner       string   `toml:"owner"`
	Readers     []string `toml:"readers"`
	Default     string   `toml:"default,omitempty"`
	Aliases     []string `toml:"aliases,omitempty"`
}

// Config 是 build-vars.toml 的顶层结构。
type Config struct {
	SchemaVersion int   `toml:"schema_version"`
	Var           []Var `toml:"var"`
}

// Read 读取并解析 build-vars.toml。
//
// 解码是严格的：未知键直接报错（旧 schema 的字段会在这里暴露）；
// schema_version 不是当前版本同样报错。
func Read(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Parse 解析 build-vars.toml 的内容。
func Parse(data []byte) (*Config, error) {
	var f Config
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if f.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("unsupported schema_version %d (want %d)", f.SchemaVersion, SchemaVersion)
	}
	return &f, nil
}
