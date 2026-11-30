package manifest

import "testing"

func TestNormalizeKind(t *testing.T) {
	//nolint:gocritic // 测试大小写与空白归一化，键故意带空格。
	cases := map[Kind]Kind{
		"DEB":     KindDeb,
		" Deb ":   KindDeb,
		"RPM":     KindRPM,
		"APK":     KindAPK,
		"TGZ":     KindTGZ,
		"tar.gz":  KindTarGz,
		"unknown": Kind("unknown"),
	}
	for in, want := range cases {
		if got := NormalizeKind(in); got != want {
			t.Fatalf("NormalizeKind(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestKindExtension(t *testing.T) {
	cases := map[Kind]string{
		KindDeb: ".deb",
		KindRPM: ".rpm",
		KindAPK: ".apk",
		KindZip: ".zip",
		KindTGZ: ".tgz",
		"DEB":   ".deb",
	}
	for in, want := range cases {
		if got := in.Extension(); got != want {
			t.Fatalf("%q.Extension()=%q, want %q", in, got, want)
		}
	}
}
