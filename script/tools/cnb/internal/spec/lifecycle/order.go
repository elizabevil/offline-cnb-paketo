// Package lifecycle 提供 CNB lifecycle 文件协议的解析与序列化。
package lifecycle

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"learn-cnb-paketo/tools/cnb/internal/spec/protocol"
)

// Order 是 order.toml 的结构化表示。
type Order struct {
	Order []OrderEntry `toml:"order"`
}

// OrderEntry 是一个 order 块（可含多个 group）。
type OrderEntry struct {
	Group []Group `toml:"group"`
}

// Group 是 order 中的一个 buildpack 引用。
type Group struct {
	ID       string `toml:"id"`
	Version  string `toml:"version,omitempty"`
	Optional bool   `toml:"optional,omitempty"`
}

// ParseOrder 解析 order.toml。
func ParseOrder(data []byte) (*Order, error) {
	var o Order
	if err := toml.Unmarshal(data, &o); err != nil {
		return nil, err
	}
	return &o, nil
}

// ReadOrder 读取并解析 order.toml。
func ReadOrder(path string) (*Order, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	o, err := ParseOrder(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return o, nil
}

// Encode 序列化为 TOML。
func (o *Order) Encode() ([]byte, error) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	enc.SetIndentTables(true)
	if err := enc.Encode(o); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Filter 只保留被 required 命中的 order 块；required 为空时返回原样。
// required 形如 "type name ... ver;type name ... ver"。
func (o *Order) Filter(required string, aliases map[string]string) *Order {
	if strings.TrimSpace(required) == "" {
		return o
	}
	want := map[string]bool{}
	for _, ref := range protocol.ParseBuildpackRefs(required) {
		want[ref.Name] = true
		// 命名差异只走显式 aliases（CNBX_BUILDPACK_ALIASES），不在比较里做等价。
		if alias, ok := aliases[ref.Name]; ok {
			want[alias] = true
		}
	}
	kept := &Order{}
	for _, e := range o.Order {
		for _, g := range e.Group {
			if want[g.ID] {
				kept.Order = append(kept.Order, e)
				break
			}
		}
	}
	return kept
}
