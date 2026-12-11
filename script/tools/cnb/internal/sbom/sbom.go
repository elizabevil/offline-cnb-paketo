// Package sbom 生成 buildpack layer 的 CycloneDX 记录。
package sbom

import (
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/jsonx"
	"os"
	"sort"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

const (
	// FormatCycloneDX 是输出格式标识。
	FormatCycloneDX = "CycloneDX"
	// SpecVersion 是 CycloneDX 版本。
	SpecVersion = "1.5"
	// TypeLibrary 表示工具链/库组件。
	TypeLibrary = "library"
	// propertyLayerType 记录 CNB 层类型。
	propertyLayerType = "cnb.layer.type"
	// jsonIndent 是输出缩进。
	jsonIndent = "  "
)

// Component 描述一个 SBOM 组件。
type Component struct {
	Type       string     `json:"type"`
	BOMRef     string     `json:"bom-ref,omitempty"`
	Name       string     `json:"name"`
	Version    string     `json:"version,omitempty"`
	PURL       string     `json:"purl,omitempty"`
	Licenses   []License  `json:"licenses,omitempty"`
	Properties []Property `json:"properties,omitempty"`
}

// License 是 SPDX 许可证或自由文本名称。
type License struct {
	License LicenseID `json:"license"`
}

// LicenseID 优先使用 SPDX id；无法确认时退回名称。
type LicenseID struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// Property 是 CycloneDX 自定义属性。
type Property struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Document 是 CycloneDX BOM。
type Document struct {
	BOMFormat   string      `json:"bomFormat"`
	SpecVersion string      `json:"specVersion"`
	Components  []Component `json:"components"`
}

// LayerOptions 描述一个 buildpack layer 组件。
type LayerOptions struct {
	Name      string
	Version   string
	Arch      string
	PURL      string
	License   string
	LayerType string
}

// Build 构造 layer SBOM。
func (o LayerOptions) Build() Document {
	ref := o.PURL
	if ref == "" {
		ref = purlPrefixGeneric + o.Name
	}
	if !strings.Contains(ref, purlVersionSep) {
		ref += purlVersionSep + o.Version
	}
	if o.Arch != "" {
		ref += purlArchQuery + o.Arch
	}
	c := Component{
		Type:    TypeLibrary,
		BOMRef:  ref,
		Version: o.Version,
		PURL:    ref,
		Name:    o.Name,
	}
	if o.License != "" {
		c.Licenses = []License{{License: LicenseID{ID: o.License}}}
	}
	if o.LayerType != "" {
		c.Properties = []Property{{Name: propertyLayerType, Value: o.LayerType}}
	}
	return NewDocument(c)
}

// NewDocument 组装并规范化一份 BOM。
func NewDocument(components ...Component) Document {
	return (Document{
		BOMFormat:   FormatCycloneDX,
		SpecVersion: SpecVersion,
		Components:  components,
	}).Finalize()
}

// Finalize 去重并排序组件，保证同一输入产生稳定输出。
func (doc Document) Finalize() Document {
	if doc.BOMFormat == "" {
		doc.BOMFormat = FormatCycloneDX
	}
	if doc.SpecVersion == "" {
		doc.SpecVersion = SpecVersion
	}
	seen := make(map[string]struct{}, len(doc.Components))
	out := make([]Component, 0, len(doc.Components))
	for _, c := range doc.Components {
		if c.Name == "" {
			continue
		}
		if c.BOMRef == "" {
			c.BOMRef = c.PURL
		}
		key := c.BOMRef
		if key == "" {
			key = c.Name + purlVersionSep + c.Version
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BOMRef != out[j].BOMRef {
			return out[i].BOMRef < out[j].BOMRef
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	doc.Components = out
	return doc
}

// Write 写出缩进 JSON。
func Write(path string, doc Document) error {
	data, err := jsonx.MarshalIndent(doc.Finalize(), "", jsonIndent)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, fsutil.FileMode)
}

// Validate 做最小输入校验。
func (o LayerOptions) Validate() error {
	if o.Name == "" {
		return fmt.Errorf("name required")
	}
	if o.Version == "" {
		return fmt.Errorf("version required")
	}
	return nil
}
