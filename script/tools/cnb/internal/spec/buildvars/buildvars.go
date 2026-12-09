// Package buildvars 解析 buildpacks/paketo/variables.toml。
package buildvars

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// SchemaVersion 是 variables.toml 的当前格式版本。
const SchemaVersion = 1

// Var 是一个 buildpack 构建变量声明。
type Var struct {
	Name      string `toml:"name"`
	Buildpack string `toml:"buildpack"`
	DefinedIn string `toml:"defined_in"`
}

// Config 是 variables.toml 的顶层结构。
type Config struct {
	Schema   int   `toml:"schema"`
	Variable []Var `toml:"variable"`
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
	if f.Schema != SchemaVersion {
		return nil, fmt.Errorf("%s: unsupported schema %d", path, f.Schema)
	}
	return &f, nil
}
