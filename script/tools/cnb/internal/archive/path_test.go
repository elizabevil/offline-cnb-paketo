package archive

import "testing"

func TestLocate(t *testing.T) {
	cases := []struct {
		name   string
		entry  string
		opts   Options
		want   string
		ok     bool
		unsafe bool
	}{
		{name: "普通条目", entry: "a/b.txt", want: "a/b.txt", ok: true},
		{name: "./ 前缀被归一", entry: "./a/b.txt", want: "a/b.txt", ok: true},
		{name: "strip 一层", entry: "top/a/b.txt", opts: Options{Strip: 1}, want: "a/b.txt", ok: true},
		{name: "strip 两层", entry: "t1/t2/a", opts: Options{Strip: 2}, want: "a", ok: true},
		{name: "层数不够 → 跳过", entry: "top", opts: Options{Strip: 1}, ok: false},
		{name: "目录条目本身 → 跳过", entry: "a/", want: "a", ok: true},
		{name: "include 命中", entry: "bin/tool", opts: Options{Include: []string{"bin/*"}}, want: "bin/tool", ok: true},
		{name: "include 未命中 → 跳过", entry: "lib/x", opts: Options{Include: []string{"bin/*"}}, ok: false},
		{name: "路径逃逸", entry: "../../etc/passwd", unsafe: true},
		{name: "绝对路径被收进 dest", entry: "/etc/passwd", want: "etc/passwd", ok: true},
		{name: "..foo 是合法文件名", entry: "..foo", want: "..foo", ok: true},
	}
	for _, c := range cases {
		loc, ok, err := locate("/dest", c.entry, c.opts)
		if c.unsafe {
			if err == nil {
				t.Errorf("%s: %q 应报逃逸", c.name, c.entry)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if ok != c.ok {
			t.Errorf("%s: ok=%v, want %v", c.name, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if loc.Name != c.want {
			t.Errorf("%s: Name=%q, want %q", c.name, loc.Name, c.want)
		}
	}
}
