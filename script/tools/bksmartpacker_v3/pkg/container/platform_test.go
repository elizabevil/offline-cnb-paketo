package container

import "testing"

func TestPlatformSlash(t *testing.T) {
	if got := PlatformSlash("linux-amd64"); got != "linux/amd64" {
		t.Fatalf("PlatformSlash = %q", got)
	}
}

func TestSplitPlatform(t *testing.T) {
	for _, tc := range []struct {
		in, os, arch string
	}{
		{"linux/arm64", "linux", "arm64"},
		{"linux-amd64", "linux", "amd64"},
		{"arm64", "linux", "arm64"},
	} {
		osName, arch := SplitPlatform(tc.in)
		if osName != tc.os || arch != tc.arch {
			t.Fatalf("SplitPlatform(%q) = %q, %q", tc.in, osName, arch)
		}
	}
}
