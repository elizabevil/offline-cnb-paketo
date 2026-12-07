package materials

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/lock"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

// TestGeneratePrunesStaleEntries 锁定后的清单里不应残留已删除的物料：
// 改名或删除 asset 后再 lock，旧条目必须被剪掉。
func TestGeneratePrunesStaleEntries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("content-" + r.URL.Path))
	}))
	defer srv.Close()

	dir := t.TempDir()
	m := &manifest.File{
		Schema: 1,
		Assets: []manifest.Asset{
			{
				ID: "keep", Version: "1.0",
				Unpack:   manifest.Unpack{Kind: "tgz", Dir: "keep/{version}"},
				Platform: map[string]manifest.Source{string(lock.PlatformAMD64): {URL: srv.URL + "/keep"}},
			},
			{
				ID: "new", Version: "2.0",
				Unpack:   manifest.Unpack{Kind: "tgz", Dir: "new/{version}"},
				Platform: map[string]manifest.Source{string(lock.PlatformAMD64): {URL: srv.URL + "/new"}},
			},
		},
	}
	// 旧锁里有一个已从清单中移除的条目。
	lf := &manifest.LockFile{Schema: 1}
	lf.Locked = []manifest.LockedAsset{
		{ID: "keep", Version: "1.0", Platform: map[string]manifest.LockedSource{
			string(lock.PlatformAMD64): {URL: srv.URL + "/keep", SHA256: "old"},
		}},
		{ID: "gone", Version: "0.1", Platform: map[string]manifest.LockedSource{
			string(lock.PlatformAMD64): {URL: srv.URL + "/gone", SHA256: "stale"},
		}},
	}

	lockPath := filepath.Join(dir, "assets.lock.toml")
	err := Generate(m, lf, nil, Options{
		BundleDir:    dir,
		LockPath:     lockPath,
		Platform:     lock.PlatformAMD64,
		LockFile:     lf,
		LockFilePath: lockPath,
		Manifest:     m,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	for _, e := range lf.Locked {
		if e.ID == "gone" {
			t.Fatalf("已从清单移除的条目仍在 lock 中：%s@%s", e.ID, e.Version)
		}
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("lock 文件未写出：%v", err)
	}
	data, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "id = 'gone'"; contains(string(data), want) {
		t.Fatalf("lock 文件仍含已移除条目：%s", want)
	}
}
