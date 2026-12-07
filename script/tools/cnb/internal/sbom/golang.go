package sbom

import (
	"debug/buildinfo"
	"fmt"
	"runtime/debug"
)

// CollectGo 从 Go 二进制内嵌的 build info 生成依赖模块清单。
func CollectGo(binary string) (Document, error) {
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return Document{}, fmt.Errorf("read build info %s: %w", binary, err)
	}
	return NewDocument(goComponents(info.Deps)...), nil
}

// goComponents 只记录依赖模块；主模块由层自身标识。
func goComponents(deps []*debug.Module) []Component {
	comps := make([]Component, 0, len(deps))
	for _, dep := range deps {
		path, version, ok := goModuleIdentity(dep)
		if !ok {
			continue
		}
		purl := GolangPURL(path, version)
		comps = append(comps, Component{
			Type:    TypeLibrary,
			BOMRef:  purl,
			Name:    path,
			Version: version,
			PURL:    purl,
		})
	}
	return comps
}

// goModuleIdentity 优先采用带版本的 replace；本地替换回退到原模块坐标。
func goModuleIdentity(dep *debug.Module) (string, string, bool) {
	if dep == nil {
		return "", "", false
	}
	path, version := dep.Path, dep.Version
	if replace := dep.Replace; replace != nil && replace.Path != "" && replace.Version != "" {
		path, version = replace.Path, replace.Version
	}
	if path == "" || version == "" {
		return "", "", false
	}
	return path, version, true
}
