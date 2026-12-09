// Package buildpack 解析 buildpack.toml 的身份字段。
package buildpack

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Meta 是 buildpack.toml 中的身份信息。
type Meta struct {
	ID      string
	Version string
}

type file struct {
	Buildpack struct {
		ID      string `toml:"id"`
		Version string `toml:"version"`
	} `toml:"buildpack"`
}

// Read 读取并校验 buildpack.toml。
func Read(path string) (Meta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Meta{}, err
	}
	var f file
	if err := toml.Unmarshal(data, &f); err != nil {
		return Meta{}, fmt.Errorf("%s: %w", path, err)
	}
	if f.Buildpack.ID == "" || f.Buildpack.Version == "" {
		return Meta{}, fmt.Errorf("%s: buildpack.id/version required", path)
	}
	return Meta{ID: f.Buildpack.ID, Version: f.Buildpack.Version}, nil
}

// OrderEntry 是 order.toml 中的一个 buildpack 引用。
type OrderEntry struct {
	ID      string
	Version string
}

// orderDoc 是 order.toml 的解析结果（不是文件句柄）。
type orderDoc struct {
	Order []struct {
		Group []struct {
			ID      string `toml:"id"`
			Version string `toml:"version"`
		} `toml:"group"`
	} `toml:"order"`
}

// ReadOrder 读取 order.toml 里的 id/version。
func ReadOrder(path string) ([]OrderEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f orderDoc
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var out []OrderEntry
	for _, o := range f.Order {
		for _, g := range o.Group {
			out = append(out, OrderEntry{ID: g.ID, Version: g.Version})
		}
	}
	return out, nil
}
