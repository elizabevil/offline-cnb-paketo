package wheels

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageClassifiesWheels(t *testing.T) {
	src := t.TempDir()
	cache := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("foo-1.0-py3-none-any.whl", "pure")
	write("bar-1.0-cp311-cp311-manylinux_x86_64.whl", "binary")
	write("baz-1.0-cp311-abi3-manylinux_x86_64.whl", "abi3")
	root, err := Stage(cache, "/layers/cache", "linux-amd64", src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(root, "/layers/cache/targets/linux-amd64-gnu/pymirror/local-") {
		t.Fatalf("root = %q", root)
	}
	for _, rel := range []string{
		"common/pure/foo-1.0-py3-none-any.whl",
		"cp311/bar-1.0-cp311-cp311-manylinux_x86_64.whl",
		"common/abi3/baz-1.0-cp311-abi3-manylinux_x86_64.whl",
	} {
		host := filepath.Join(cache, "targets", "linux-amd64-gnu", "pymirror", filepath.Base(root), rel)
		if _, err := os.Stat(host); err != nil {
			t.Fatalf("missing %s: %v", host, err)
		}
	}
}

func TestStageChangesHashWithContent(t *testing.T) {
	src := t.TempDir()
	cache := t.TempDir()
	file := filepath.Join(src, "foo-1.0-py3-none-any.whl")
	if err := os.WriteFile(file, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Stage(cache, "/layers/cache", "linux-amd64", src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := Stage(cache, "/layers/cache", "linux-amd64", src)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("hash did not change: %s", first)
	}
}

func TestStageStagesSdists(t *testing.T) {
	src := t.TempDir()
	cache := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("foo-1.0-py3-none-any.whl", "pure")
	write("docopt-0.6.2.tar.gz", "sdist")
	write("zipsdist-1.0.zip", "zip")
	root, err := Stage(cache, "/layers/cache", "linux-amd64", src)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cache, "targets", "linux-amd64-gnu", "pymirror", filepath.Base(root))
	for _, rel := range []string{
		"common/pure/foo-1.0-py3-none-any.whl",
		"flat/docopt-0.6.2.tar.gz",
		"flat/zipsdist-1.0.zip",
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
}

func TestStageRejectsEmptyDir(t *testing.T) {
	_, err := Stage(t.TempDir(), "/layers/cache", "linux-amd64", t.TempDir())
	if err == nil {
		t.Fatal("expected error for empty source")
	}
	if !strings.Contains(err.Error(), ".whl/.tar.gz/.zip") {
		t.Fatalf("error not actionable: %v", err)
	}
}
