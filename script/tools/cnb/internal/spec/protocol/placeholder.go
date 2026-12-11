package protocol

import (
	"fmt"
	"strings"
)

// 占位符语法是协议的一部分，扫描与展开只此一处：其它包要取引用或要替换，
// 都调这里，不要各自再写一遍扫描逻辑。
//
// 协议规则：
//
//	${name}    引用
//	$${name}   转义 → 字面量 ${name}
//	$$         转义 → 字面量 $
//
// 未闭合的 ${name（缺 }）是配置写错，展开时报错。

// PlaceholderEscape 是转义前缀：$${...} 输出字面量 ${...}，$$ 输出 $。
const PlaceholderEscape = "$$"

// 命名空间：占位符名的第一段。命名空间的拼法是协议的一部分，
// 业务代码用这些常量与助手，不要自己写 "artifact." 这类字面量。
const (
	// NamespaceAsset 是物料：asset.<id>.<field>。
	NamespaceAsset = "asset"
	// NamespaceArtifact 是归档文件：artifact.<id>。
	NamespaceArtifact = "artifact"
	// NamespaceImage 是镜像域：image.<field>。
	NamespaceImage = "image"
	// NamespaceMetadata 是资源元信息：metadata.<field>。
	NamespaceMetadata = "metadata"
	// NamespaceOutput 是产出镜像引用：output.<id>。
	NamespaceOutput = "output"
	// NamespaceRuntime 是解析出的根：runtime.<field>。
	NamespaceRuntime = "runtime"
	// NamespaceTarget 是当前 target：target.<field>。
	NamespaceTarget = "target"
	// NamespaceUpstreams 是上游镜像：upstreams.<id>。
	NamespaceUpstreams = "upstreams"
	// NamespaceVariant 是当前变体：variant.<field>。
	NamespaceVariant = "variant"
)

// TargetName 拼 target.<field>。
func TargetName(field string) string { return NamespaceTarget + "." + field }

// RuntimeName 拼 runtime.<field>。
func RuntimeName(field string) string { return NamespaceRuntime + "." + field }

// VariantName 拼 variant.<field>。
func VariantName(field string) string { return NamespaceVariant + "." + field }

// ImageName 拼 image.<field>。
func ImageName(field string) string { return NamespaceImage + "." + field }

// MetadataName 拼 metadata.<field>。
func MetadataName(field string) string { return NamespaceMetadata + "." + field }

// UpstreamsName 拼 upstreams.<id>。
func UpstreamsName(id string) string { return NamespaceUpstreams + "." + id }

// SplitNamespace 拆占位符名的命名空间与其余部分。
func SplitNamespace(name string) (ns, rest string, ok bool) {
	ns, rest, ok = strings.Cut(name, ".")
	if !ok || ns == "" || rest == "" {
		return "", "", false
	}
	return ns, rest, true
}

// ArtifactID 拆 artifact.<id> 里的 id。
func ArtifactID(name string) (string, bool) {
	ns, rest, ok := SplitNamespace(name)
	if !ok || ns != NamespaceArtifact {
		return "", false
	}
	return rest, true
}

// AssetID 拆 asset.<id>.<field> 里的 id 与 field。
func AssetID(name string) (id, field string, ok bool) {
	ns, rest, ok := SplitNamespace(name)
	if !ok || ns != NamespaceAsset {
		return "", "", false
	}
	id, field, ok = strings.Cut(rest, ".")
	if !ok || id == "" || field == "" {
		return "", "", false
	}
	return id, field, true
}

// UpstreamsID 拆 upstreams.<id> 里的 id。
func UpstreamsID(name string) (string, bool) {
	ns, rest, ok := SplitNamespace(name)
	if !ok || ns != NamespaceUpstreams {
		return "", false
	}
	return rest, true
}

// targetScopedNamespaces 是在具体 target 下才有确定值的命名空间。
var targetScopedNamespaces = []string{
	NamespaceTarget,
	NamespaceUpstreams,
	NamespaceVariant,
	NamespaceOutput,
	NamespaceArtifact,
}

// IsTargetScoped 判断占位符是否依赖具体 target。
//
// 物料命名空间里只有 path / image 按平台取值，version 是全局的。
func IsTargetScoped(name string) bool {
	for _, ns := range targetScopedNamespaces {
		if strings.HasPrefix(name, ns+".") {
			return true
		}
	}
	if strings.HasPrefix(name, NamespaceAsset+".") {
		return strings.HasSuffix(name, ".path") || strings.HasSuffix(name, ".image")
	}
	return false
}

// tokenKind 是扫描出的片段类型。
type tokenKind int

const (
	// tokenRef 是引用 ${name}。
	tokenRef tokenKind = iota
	// tokenEscapedRef 是转义的引用 $${name}（输出字面量 ${name}）。
	tokenEscapedRef
	// tokenEscapedDollar 是转义的 $（输出字面量 $）。
	tokenEscapedDollar
)

// token 是扫描出的一个片段。
type token struct {
	kind tokenKind
	// name 是占位符名（不含 ${}）。
	name string
	// start / end 是片段在原串里的位置（end 不含）。
	start, end int
}

// scanTokens 扫描字符串里的占位符片段。
func scanTokens(s string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		if s[i] != '$' {
			i++
			continue
		}
		if i+1 >= len(s) {
			i++
			continue
		}
		switch s[i+1] {
		case '$':
			// $${name} 是转义的引用；$$ 是字面量 $
			if i+2 < len(s) && s[i+2] == '{' {
				name, end, err := scanName(s, i+1)
				if err != nil {
					return nil, err
				}
				out = append(out, token{kind: tokenEscapedRef, name: name, start: i, end: end})
				i = end
				continue
			}
			out = append(out, token{kind: tokenEscapedDollar, start: i, end: i + 2})
			i += 2
		case '{':
			name, end, err := scanName(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, token{kind: tokenRef, name: name, start: i, end: end})
			i = end
		default:
			i++
		}
	}
	return out, nil
}

// scanName 解析 "${name}"：返回名字与结束位置（"}" 之后）。
func scanName(s string, start int) (string, int, error) {
	rest := s[start+2:]
	idx := strings.IndexByte(rest, '}')
	if idx < 0 {
		return "", 0, fmt.Errorf("unclosed placeholder: %s", s[start:])
	}
	return rest[:idx], start + 2 + idx + 1, nil
}

// PlaceholderNames 返回字符串里的全部占位符名（不含 ${}，不含转义写法）。
//
// 用于"这个字符串引用了哪些占位符"（如阶段参数里的 ${artifact.<id>}）。
func PlaceholderNames(s string) []string {
	tokens, err := scanTokens(s)
	if err != nil {
		return nil
	}
	var out []string
	for _, t := range tokens {
		if t.kind == tokenRef {
			out = append(out, t.name)
		}
	}
	return out
}

// Expand 按协议规则展开字符串里的占位符。
//
// lookup 返回替换值与是否已知；未知的占位符名按出现顺序返回在 unknown 里
// （由调用方决定怎么报错），原样保留在结果中。
func Expand(s string, lookup func(name string) (value string, known bool)) (string, []string, error) {
	tokens, err := scanTokens(s)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	last := 0
	var unknown []string
	seen := map[string]bool{}
	for _, t := range tokens {
		b.WriteString(s[last:t.start])
		switch t.kind {
		case tokenRef:
			value, ok := lookup(t.name)
			if !ok {
				if !seen[t.name] {
					seen[t.name] = true
					unknown = append(unknown, t.name)
				}
				b.WriteString(Placeholder(t.name))
				break
			}
			b.WriteString(value)
		case tokenEscapedRef:
			b.WriteString(PlaceholderPrefix + t.name + PlaceholderSuffix)
		case tokenEscapedDollar:
			b.WriteByte('$')
		}
		last = t.end
	}
	b.WriteString(s[last:])
	return b.String(), unknown, nil
}
