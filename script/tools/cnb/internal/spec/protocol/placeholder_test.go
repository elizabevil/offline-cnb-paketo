package protocol

import "testing"

// 占位符语法是协议的一部分：引用、转义、未闭合的行为都锁在这里。
func TestExpand(t *testing.T) {
	values := map[string]string{
		"target.arch":      "amd64",
		"asset.uv.version": "0.13.10",
	}
	lookup := func(name string) (string, bool) {
		v, ok := values[name]
		return v, ok
	}
	cases := []struct {
		in      string
		want    string
		unknown []string
	}{
		{"${target.arch}", "amd64", nil},
		{"arch=${target.arch} go=${target.arch}", "arch=amd64 go=amd64", nil},
		{"$${target.arch}", "${target.arch}", nil}, // 转义 → 字面量
		{"$$", "$", nil},                    // 转义 → 字面量 $
		{"$$${target.arch}", "$amd64", nil}, // $$ 字面量 $ + ${} 引用
		{"no placeholder", "no placeholder", nil},
		{"${ghost}", "${ghost}", []string{"ghost"}}, // 未知：原样保留并报出
	}
	for _, c := range cases {
		got, unknown, err := Expand(c.in, lookup)
		if err != nil {
			t.Errorf("Expand(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Expand(%q) = %q, want %q", c.in, got, c.want)
		}
		if len(unknown) != len(c.unknown) {
			t.Errorf("Expand(%q) unknown = %v, want %v", c.in, unknown, c.unknown)
			continue
		}
		for i := range unknown {
			if unknown[i] != c.unknown[i] {
				t.Errorf("Expand(%q) unknown = %v, want %v", c.in, unknown, c.unknown)
				break
			}
		}
	}
}

func TestExpandUnclosed(t *testing.T) {
	if _, _, err := Expand("${unclosed", func(string) (string, bool) { return "", false }); err == nil {
		t.Fatal("未闭合的占位符应报错")
	}
}

func TestPlaceholderNames(t *testing.T) {
	got := PlaceholderNames("a=${target.arch} b=$${target.arch} c=${asset.uv.version}")
	want := []string{"target.arch", "asset.uv.version"}
	if len(got) != len(want) {
		t.Fatalf("PlaceholderNames = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("PlaceholderNames[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
