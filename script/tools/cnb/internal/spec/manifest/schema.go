package manifest

import (
	"strconv"
	"strings"
)

// TOML 段落名与键名是清单协议的一部分，集中在此维护：
// 约定变化（如改段落命名）只需改这里的常量与构造函数。
const (
	// SectionAsset 是每个物料的顶层段落。
	SectionAsset = "[[asset]]"
	// SectionAssetPrefix 是物料条目内子表的前缀（[asset.unpack] 等）。
	SectionAssetPrefix = "[asset."
	// SectionPlatformPrefix 是平台段前缀，后缀为平台名。
	SectionPlatformPrefix = SectionAssetPrefix + "platform."
	// SectionPlatformSuffix 是平台段后缀。
	SectionPlatformSuffix = "]"

	// KeyID / KeyVersion 是物料条目的键名。
	KeyID      = "id"
	KeyVersion = "version"

	// KeySHA256 / KeySize / KeySource 是写回时用到的键名。
	KeySHA256 = "sha256"
	KeySize   = "size"
	KeySource = "source"

	// SectionUnpack 是物料解包子表：[asset.unpack]。
	SectionUnpack = SectionAssetPrefix + "unpack"
	// KeyDir / KeyExpect / KeyInclude / KeyStrip 是解包子表里的键名。
	KeyDir     = "dir"
	KeyExpect  = "expect"
	KeyInclude = "include"
	KeyStrip   = "strip"
)

// FieldPath 渲染清单里的字段路径：<段>.<键>。
func FieldPath(section, field string) string { return section + "." + field }

// ListFieldPath 渲染清单里列表字段的单项路径：<段>.<键>[<i>]。
func ListFieldPath(section, field string, index int) string {
	return FieldPath(section, field) + "[" + strconv.Itoa(index) + "]"
}

// Section 返回平台段名，例如 [asset.platform.linux-amd64]。
func (platform Platform) Section() string {
	return SectionPlatformPrefix + string(platform) + SectionPlatformSuffix
}

// Arch 从平台名取架构（linux-amd64 / darwin-arm64 → amd64 / arm64）。
// 格式不合法时原样返回。
func (platform Platform) Arch() string {
	if _, arch, ok := strings.Cut(string(platform), "-"); ok {
		return arch
	}
	return string(platform)
}
