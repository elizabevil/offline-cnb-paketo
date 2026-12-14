package manifest

import (
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// errFieldRef 是错误信息里的字段名。
const errFieldRef = "ref"

// refSeparator 是 id 与 version 之间的分隔符。
const refSeparator = "@"

// AssetRef 是解析后的物料引用 id@version。
type AssetRef struct {
	ID      string
	Version string
}

// ParseRef 解析 "id@version"；没有 @ 时 Version 为空。
func ParseRef(s string) (AssetRef, error) {
	if s == "" {
		return AssetRef{}, &errs.Invalid{Field: errFieldRef, Value: s, Reason: "empty"}
	}
	id, version, hasVer := strings.Cut(s, refSeparator)
	if id == "" {
		return AssetRef{}, &errs.Invalid{Field: errFieldRef, Value: s, Reason: "empty id"}
	}
	if hasVer && version == "" {
		return AssetRef{}, &errs.Invalid{Field: errFieldRef, Value: s, Reason: "empty version"}
	}
	return AssetRef{ID: id, Version: version}, nil
}

// MustParseRef 用于已知合法的静态字符串。
func MustParseRef(s string) AssetRef {
	r, err := ParseRef(s)
	if err != nil {
		panic(err)
	}
	return r
}

// RefOf 按固定规则拼装引用：id@version。
func RefOf(id, version string) Ref { return id + refSeparator + version }

// String 还原为 id@version 形式。
func (r AssetRef) String() string {
	if r.Version == "" {
		return r.ID
	}
	return RefOf(r.ID, r.Version)
}
