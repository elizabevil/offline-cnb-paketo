package wheels

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stagedDir(t *testing.T, cache, root string) string {
	t.Helper()
	return filepath.Join(cache, "targets", "linux-amd64-gnu", "pymirror", filepath.Base(root))
}

func TestStageStagesFlatFiles(t *testing.T) {
	src, cache := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	writeFile(t, src, "bar-1.0-cp311-cp311-manylinux_x86_64.whl", "binary")
	writeFile(t, src, "docopt-0.6.2.tar.gz", "sdist")
	writeFile(t, src, "ignored.txt", "not a distribution")

	root, err := Stage(cache, "/layers/cache", "linux-amd64", src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(root, "/layers/cache/targets/linux-amd64-gnu/pymirror/local-") {
		t.Fatalf("root = %q", root)
	}
	dir := stagedDir(t, cache, root)
	for _, name := range []string{
		"foo-1.0-py3-none-any.whl",
		"bar-1.0-cp311-cp311-manylinux_x86_64.whl",
		"docopt-0.6.2.tar.gz",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	for _, unwanted := range []string{"common", "cp311", "flat", "ignored.txt"} {
		if _, err := os.Stat(filepath.Join(dir, unwanted)); err == nil {
			t.Fatalf("unexpected %s in flat layout", unwanted)
		}
	}
}

func TestStageHashIgnoresSourceLayout(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeFile(t, first, "foo-1.0-py3-none-any.whl", "pure")
	writeFile(t, first, "bar-1.0-cp311-cp311-manylinux_x86_64.whl", "binary")
	writeFile(t, second, "nested/dir/foo-1.0-py3-none-any.whl", "pure")
	writeFile(t, second, "bar-1.0-cp311-cp311-manylinux_x86_64.whl", "binary")

	cache := t.TempDir()
	a, err := Stage(cache, "/layers/cache", "linux-amd64", first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Stage(cache, "/layers/cache", "linux-amd64", second)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("hash depends on source layout: %s != %s", a, b)
	}
}

func TestStageChangesHashWithContent(t *testing.T) {
	src, cache := t.TempDir(), t.TempDir()
	file := filepath.Join(src, "foo-1.0-py3-none-any.whl")
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "one")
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

func TestStageRejectsDuplicateNames(t *testing.T) {
	src := t.TempDir()
	writeFile(t, src, "a/foo-1.0-py3-none-any.whl", "one")
	writeFile(t, src, "b/foo-1.0-py3-none-any.whl", "two")
	_, err := Stage(t.TempDir(), "/layers/cache", "linux-amd64", src)
	if err == nil || !strings.Contains(err.Error(), "duplicate distribution file") {
		t.Fatalf("expected duplicate error, got %v", err)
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

type memSource struct{ files map[string]string }

func (m memSource) Files() ([]File, error) {
	out := make([]File, 0, len(m.files))
	for name, body := range m.files {
		body := body
		out = append(out, File{
			Name: name,
			Size: int64(len(body)),
			Open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(body)), nil },
		})
	}
	return out, nil
}

func TestStagerUsesLayout(t *testing.T) {
	src := memSource{files: map[string]string{"foo-1.0-py3-none-any.whl": "pure"}}
	root := t.TempDir()
	hash, err := Stager{Source: src, Layout: FlatLayout{}}.Stage(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "local-"+hash, "foo-1.0-py3-none-any.whl")); err != nil {
		t.Fatalf("flat layout missing file: %v", err)
	}
}

func TestStageRebuildsOnLayoutChange(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	stager := Stager{Source: DirSource{Path: src}, Layout: FlatLayout{}}
	hash, err := stager.Stage(root)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "local-"+hash)
	// 模拟上一次使用分类布局的残留（有标记但布局不同）
	writeFile(t, dest, "common/pure/foo-1.0-py3-none-any.whl", "stale")
	if err := os.WriteFile(filepath.Join(dest, layoutMarker), []byte("classified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := stager.Stage(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "common")); err == nil {
		t.Fatal("旧布局目录未被清理")
	}
	if _, err := os.Stat(filepath.Join(dest, "foo-1.0-py3-none-any.whl")); err != nil {
		t.Fatalf("扁平文件缺失: %v", err)
	}
}

func TestStageRebuildsWithoutMarker(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	stager := Stager{Source: DirSource{Path: src}, Layout: FlatLayout{}}
	hash, err := stager.Stage(root)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "local-"+hash)
	// 旧版本目录没有布局标记
	writeFile(t, dest, "common/pure/foo-1.0-py3-none-any.whl", "stale")
	if err := os.Remove(filepath.Join(dest, layoutMarker)); err != nil {
		t.Fatal(err)
	}
	if _, err := stager.Stage(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "common")); err == nil {
		t.Fatal("无标记的旧目录未被清理")
	}
}

func TestStageRepairsMissingFile(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	stager := Stager{Source: DirSource{Path: src}, Layout: FlatLayout{}}
	hash, err := stager.Stage(root)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "local-"+hash)
	if err := os.Remove(filepath.Join(dest, "foo-1.0-py3-none-any.whl")); err != nil {
		t.Fatal(err)
	}
	if _, err := stager.Stage(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "foo-1.0-py3-none-any.whl")); err != nil {
		t.Fatalf("缺失文件未被修复: %v", err)
	}
}

// flakySource 在第 failAt 次 Open 时失败，用于模拟写入中断。
type flakySource struct {
	files  map[string]string
	opens  int
	failAt int
}

func (f *flakySource) Files() ([]File, error) {
	names := make([]string, 0, len(f.files))
	for name := range f.files {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]File, 0, len(names))
	for _, name := range names {
		body := f.files[name]
		out = append(out, File{Name: name, Size: int64(len(body)), Open: func() (io.ReadCloser, error) {
			f.opens++
			if f.opens == f.failAt {
				return nil, os.ErrPermission
			}
			return io.NopCloser(strings.NewReader(body)), nil
		}})
	}
	return out, nil
}

func TestStagePublishesWithoutTempLeftover(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	hash, err := Stager{Source: DirSource{Path: src}, Layout: FlatLayout{}}.Stage(root)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) {
			t.Fatalf("临时目录未清理: %s", e.Name())
		}
		if strings.HasPrefix(filepath.Base(e.Name()), ".stale-") {
			t.Fatalf("旧目录残留: %s", e.Name())
		}
	}
	if !stagedValid(filepath.Join(root, "local-"+hash), "flat", mustFiles(t, src)) {
		t.Fatal("发布后的目录未通过校验")
	}
}

func TestStageFailureDoesNotPublish(t *testing.T) {
	root := t.TempDir()
	src := &flakySource{files: map[string]string{
		"a-1.0-py3-none-any.whl": "a",
		"b-1.0-py3-none-any.whl": "b",
	}, failAt: 4} // 2 次哈希 + 第 2 次拷贝失败
	if _, err := (Stager{Source: src, Layout: FlatLayout{}}).Stage(root); err == nil {
		t.Fatal("预期失败")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("失败后不应留下任何目录: %v", entries)
	}
}

func TestStageSweepsStaleTemps(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	stale := filepath.Join(root, tempPrefix+"dead-1")
	if err := os.MkdirAll(stale, 0o775); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * staleTempAge)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := (Stager{Source: DirSource{Path: src}, Layout: FlatLayout{}}).Stage(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("陈旧临时目录未被回收")
	}
}

func TestStageConcurrently(t *testing.T) {
	src, root := t.TempDir(), t.TempDir()
	writeFile(t, src, "foo-1.0-py3-none-any.whl", "pure")
	stager := Stager{Source: DirSource{Path: src}, Layout: FlatLayout{}}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := stager.Stage(root); errs <- err }()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("并发构建失败: %v", err)
		}
	}
	files, err := (DirSource{Path: src}).Files()
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := contentHash(files)
	if !stagedValid(filepath.Join(root, "local-"+hash), "flat", files) {
		t.Fatal("并发发布后目录不完整")
	}
}

func mustFiles(t *testing.T, dir string) []File {
	t.Helper()
	files, err := (DirSource{Path: dir}).Files()
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestContentHashOrderIndependent(t *testing.T) {
	a := memSource{files: map[string]string{"b-1.0-py3-none-any.whl": "b", "a-1.0-py3-none-any.whl": "a"}}
	b := memSource{files: map[string]string{"a-1.0-py3-none-any.whl": "a", "b-1.0-py3-none-any.whl": "b"}}
	fa, err := a.Files()
	if err != nil {
		t.Fatal(err)
	}
	fb, err := b.Files()
	if err != nil {
		t.Fatal(err)
	}
	ha, err := contentHash(fa)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := contentHash(fb)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("hash 依赖输入顺序: %s != %s", ha, hb)
	}
}
