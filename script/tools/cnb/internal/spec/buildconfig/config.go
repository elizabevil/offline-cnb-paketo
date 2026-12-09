// Package buildconfig 解析 build-vars.toml。
package buildconfig

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Validation 是变量值校验规则。
type Validation struct {
	Pattern string   `toml:"pattern"`
	Enum    []string `toml:"enum"`
	Min     *int     `toml:"min"`
	Max     *int     `toml:"max"`
}

// SchemaVersion 是 build-vars.toml 的当前格式版本。
const SchemaVersion = 1

// Var 是一个构建期环境变量定义。
type Var struct {
	Name           string     `toml:"name"`
	Type           string     `toml:"type"`
	Kind           string     `toml:"kind"`
	AllowedSources []string   `toml:"allowed_sources"`
	Readers        []string   `toml:"readers"`
	Phase          string     `toml:"phase"`
	Required       bool       `toml:"required"`
	Sensitive      bool       `toml:"sensitive"`
	DefaultPolicy  string     `toml:"default_policy"`
	Validation     Validation `toml:"validation"`
	Aliases        []string   `toml:"aliases"`
	Deprecated     bool       `toml:"deprecated"`
	Replacement    string     `toml:"replacement"`
	Description    string     `toml:"description"`
}

// Config 是 build-vars.toml 的顶层结构。
type Config struct {
	SchemaVersion int   `toml:"schema_version"`
	Var           []Var `toml:"var"`
}

// Read 读取并校验基础结构。
func Read(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f Config
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%s: unsupported schema_version %d", path, f.SchemaVersion)
	}
	return &f, nil
}
