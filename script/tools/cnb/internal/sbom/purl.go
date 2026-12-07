package sbom

import (
	"regexp"
	"strings"
)

const (
	// purl 前缀与版本分隔符。
	purlPrefixGeneric = "pkg:generic/"
	purlPrefixGolang  = "pkg:golang/"
	purlPrefixPypi    = "pkg:pypi/"
	purlPrefixNpm     = "pkg:npm/"
	purlVersionSep    = "@"
	purlArchQuery     = "?arch="
	// npmScopePrefix 是 purl 中 scoped 包命名空间的编码。
	npmScopePrefix = "%40"
	// npmScopeMarker 标记 npm scoped 包名。
	npmScopeMarker = "@"
)

var pypiSeparators = regexp.MustCompile(`[-_.]+`)

// GolangPURL 返回 Go 模块的 purl。
func GolangPURL(path, version string) string {
	return purlPrefixGolang + path + purlVersionSep + version
}

// PypiPURL 返回按 PEP 503 归一化名称的 pypi purl。
func PypiPURL(name, version string) string {
	return purlPrefixPypi + NormalizePypiName(name) + purlVersionSep + version
}

// NormalizePypiName 把项目名转成 PEP 503 规范形式。
func NormalizePypiName(name string) string {
	return strings.ToLower(pypiSeparators.ReplaceAllString(name, "-"))
}

// NpmPURL 返回 npm purl；scoped 包的命名空间按 purl 规范编码为 %40scope。
func NpmPURL(name, version string) string {
	name = strings.TrimPrefix(name, "/")
	if scope, pkg, ok := strings.Cut(name, "/"); ok && strings.HasPrefix(scope, npmScopeMarker) {
		name = npmScopePrefix + strings.TrimPrefix(scope, npmScopeMarker) + "/" + pkg
	}
	return purlPrefixNpm + name + purlVersionSep + version
}
