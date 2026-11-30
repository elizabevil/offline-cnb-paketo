// Package images 解析 docker/images.toml。
package images

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Entry 是一个镜像组件变体。
type Entry struct {
	ID         string   `toml:"id"`
	Component  string   `toml:"component"`
	Variant    string   `toml:"variant"`
	Default    bool     `toml:"default"`
	Mode       string   `toml:"mode"`
	Dockerfile string   `toml:"dockerfile"`
	Artifact   string   `toml:"artifact"`
	Requires   []string `toml:"requires"`
	Tests      []string `toml:"tests"`
}

// SchemaVersion 是当前 images.toml 格式版本。
const SchemaVersion = 2

// File 是 images.toml 的顶层结构。
type File struct {
	Schema int     `toml:"schema"`
	Image  []Entry `toml:"image"`
}

// Read 读取并校验 images.toml 的基础结构。
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Schema != SchemaVersion {
		return nil, fmt.Errorf("%s: unsupported schema %d", path, f.Schema)
	}
	if len(f.Image) == 0 {
		return nil, fmt.Errorf("%s: no [[image]] entries", path)
	}
	return &f, nil
}
