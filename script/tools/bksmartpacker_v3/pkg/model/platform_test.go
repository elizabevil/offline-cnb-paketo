package model

import "testing"

func TestParsePlatform(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Platform
	}{
		{"linux/arm64", Platform{OS: "linux", Arch: "arm64"}},
		{"linux-amd64", Platform{OS: "linux", Arch: "amd64"}},
		{"arm64", Platform{OS: "linux", Arch: "arm64"}},
		{"", Platform{}},
		{"  linux/arm64  ", Platform{OS: "linux", Arch: "arm64"}},
	} {
		if got := ParsePlatform(tc.in); got != tc.want {
			t.Fatalf("ParsePlatform(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestPlatformValidAndSlash(t *testing.T) {
	if (Platform{}).Valid() {
		t.Fatal("空平台应当无效")
	}
	if !(Platform{OS: "linux", Arch: "arm64"}).Valid() {
		t.Fatal("完整平台应当有效")
	}
	if got := (Platform{OS: "linux", Arch: "arm64"}).Slash(); got != "linux/arm64" {
		t.Fatalf("Slash = %q", got)
	}
}
