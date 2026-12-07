package imagefmt

import "testing"

// TestNormalizeImageRef 镜像引用规范化：只接受 registry 引用，
// docker:// 前缀去掉，query/fragment 拒绝。
func TestNormalizeImageRef(t *testing.T) {
	ok := map[string]string{
		"docker.io/library/debian:trixie-slim":          "docker.io/library/debian:trixie-slim",
		"docker://docker.io/library/debian:trixie-slim": "docker.io/library/debian:trixie-slim",
		"  docker.io/library/debian:trixie-slim  ":      "docker.io/library/debian:trixie-slim",
		"mirror.example.com/team/app:1.0":               "mirror.example.com/team/app:1.0",
	}
	for in, want := range ok {
		got, err := NormalizeImageRef(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}

	bad := []string{
		"",
		"docker://",
		"http://example.com/app",
		"docker://example.com/app?x=1",
		"docker://example.com/app#frag",
	}
	for _, in := range bad {
		if _, err := NormalizeImageRef(in); err == nil {
			t.Fatalf("%q 应报错", in)
		}
	}
}
