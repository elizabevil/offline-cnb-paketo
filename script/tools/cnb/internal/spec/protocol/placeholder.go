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
