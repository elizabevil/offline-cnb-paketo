// Package sbom 生成 buildpack layer 的 CycloneDX 记录。
package sbom

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const (
	// FormatCycloneDX 是输出格式标识。
	FormatCycloneDX = "CycloneDX"
	// SpecVersion 是 CycloneDX 版本。
	SpecVersion = "1.5"
	// TypeLibrary 表示工具链/库组件。
	TypeLibrary = "library"
)

// Component 描述一个 SBOM 组件。
type Component struct {
	Type       string     `json:"type"`
	BOMRef     string     `json:"bom-ref,omitempty"`
	Name       string     `json:"name"`
	Version    string     `json:"version"`
	PURL       string     `json:"purl,omitempty"`
	Licenses   []License  `json:"licenses,omitempty"`
	Properties []Property `json:"properties,omitempty"`
}

// License 是 SPDX 许可证。
type License struct {
	License LicenseID `json:"license"`
}

// LicenseID 是 SPDX 标识。
type LicenseID struct {
	ID string `json:"id"`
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

// BuildLayer 构造 layer SBOM。
func BuildLayer(o LayerOptions) Document {
	ref := o.PURL
	if ref == "" {
		ref = "pkg:generic/" + o.Name
	}
	if !strings.Contains(ref, "@") {
		ref += "@" + o.Version
	}
	if o.Arch != "" {
		ref += "?arch=" + o.Arch
	}
	c := Component{
		Type:    TypeLibrary,
		BOMRef:  ref,
		Name:    o.Name,
		Version: o.Version,
		PURL:    ref,
	}
	if o.License != "" {
		c.Licenses = []License{{License: LicenseID{ID: o.License}}}
	}
	if o.LayerType != "" {
		c.Properties = []Property{{Name: "cnb.layer.type", Value: o.LayerType}}
	}
	return Document{BOMFormat: FormatCycloneDX, SpecVersion: SpecVersion, Components: []Component{c}}
}

// Write 写出缩进 JSON。
func Write(path string, doc Document) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// Validate 做最小输入校验。
func Validate(o LayerOptions) error {
	if o.Name == "" {
		return fmt.Errorf("name required")
	}
	if o.Version == "" {
		return fmt.Errorf("version required")
	}
	return nil
}
