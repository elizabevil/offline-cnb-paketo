package sbom

import (
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/jsonx"
	"os"
	"path/filepath"
)

const nodeManifestName = "package.json"

// CollectNode 扫描 node_modules 目录树中的 package.json 生成组件清单。
//
// 不依赖具体包管理器：npm/yarn 的平铺或嵌套目录、pnpm 的 .pnpm 实体目录
// 都能覆盖；软链不跟随，避免重复与环。
func CollectNode(modules string) (Document, error) {
	info, err := os.Stat(modules)
	if err != nil {
		return Document{}, fmt.Errorf("modules %s: %w", modules, err)
	}
	if !info.IsDir() {
		return Document{}, fmt.Errorf("modules %s: not a directory", modules)
	}
	var comps []Component
	err = filepath.WalkDir(modules, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != nodeManifestName {
			return nil
		}
		// 单个包的清单缺失或损坏时跳过，不因一个包失败整层 SBOM。
		if c, ok := readNodePackage(path); ok {
			comps = append(comps, c)
		}
		return nil
	})
	if err != nil {
		return Document{}, fmt.Errorf("walk %s: %w", modules, err)
	}
	return NewDocument(comps...), nil
}

// nodePackage 只取生成 SBOM 需要的字段。
type nodePackage struct {
	Name     string           `json:"name"`
	Version  string           `json:"version"`
	License  jsonx.RawMessage `json:"license"`
	Licenses jsonx.RawMessage `json:"licenses"`
}

func readNodePackage(path string) (Component, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Component{}, false
	}
	var pkg nodePackage
	if jsonx.Unmarshal(data, &pkg) != nil || pkg.Name == "" || pkg.Version == "" {
		return Component{}, false
	}
	purl := NpmPURL(pkg.Name, pkg.Version)
	c := Component{
		Type:    TypeLibrary,
		BOMRef:  purl,
		Name:    pkg.Name,
		Version: pkg.Version,
		PURL:    purl,
	}
	if lic, ok := nodeLicense(pkg.License, pkg.Licenses); ok {
		c.Licenses = []License{{License: lic}}
	}
	return c, true
}

// nodeLicense 兼容 license 的字符串/对象/数组写法与旧版 licenses 数组。
func nodeLicense(license, licenses jsonx.RawMessage) (LicenseID, bool) {
	if lic, ok := licenseValue(license); ok {
		return lic, true
	}
	var list []jsonx.RawMessage
	if jsonx.Unmarshal(licenses, &list) == nil {
		for _, raw := range list {
			if lic, ok := licenseValue(raw); ok {
				return lic, true
			}
		}
	}
	return LicenseID{}, false
}

func licenseValue(raw jsonx.RawMessage) (LicenseID, bool) {
	if len(raw) == 0 {
		return LicenseID{}, false
	}
	var text string
	if jsonx.Unmarshal(raw, &text) == nil {
		return licenseFromText(text)
	}
	var obj struct {
		Type string `json:"type"`
	}
	if jsonx.Unmarshal(raw, &obj) == nil && obj.Type != "" {
		return licenseFromText(obj.Type)
	}
	var list []jsonx.RawMessage
	if jsonx.Unmarshal(raw, &list) == nil {
		for _, item := range list {
			if lic, ok := licenseValue(item); ok {
				return lic, true
			}
		}
	}
	return LicenseID{}, false
}
