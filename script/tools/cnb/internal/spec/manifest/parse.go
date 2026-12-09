package manifest

import (
	"github.com/pelletier/go-toml/v2"
)

// Parse 解析 assets.toml。
func Parse(data []byte) (*Manifest, error) {
	var f Manifest
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// Encode 序列化为 TOML（仅用于生成模板）。
func (f *Manifest) Encode() ([]byte, error) { return toml.Marshal(f) }
