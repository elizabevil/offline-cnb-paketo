package materials

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/materials/transport"
	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

func sha256hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// TestLockedSourceForUsesPlatform 复现并防御多平台锁定交叉下载：
// resolveSource(a, platform, opts) 的结果必须与 platform 一致，
// 而不是 opts.Platform（历史 bug 会把 amd64 归档写进 arm64 路径）。
func TestLockedSourceForUsesPlatform(t *testing.T) {
	amd := []byte("amd64-content")
	arm := []byte("arm64-content-different")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/amd64":
			_, _ = w.Write(amd)
		case "/arm64":
			_, _ = w.Write(arm)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	a := &manifest.Asset{
		ID: "x", Version: "1.0",
		Unpack: manifest.Unpack{Kind: "tgz", Dir: "x/${version}"},
		Platform: map[string]manifest.Source{
			string(manifest.PlatformAMD64): {URL: srv.URL + "/amd64"},
			string(manifest.PlatformARM64): {URL: srv.URL + "/arm64"},
		},
	}
	opts := Options{
		BundleDir:    t.TempDir(),
		ManifestPath: "assets.toml", // 清单路径非空 → 允许回填校验信息
		Fetch:        transport.Config{},
		// 故意传错：请求锁定 amd64，但 opts.Platform 是 arm64。
		Platform: manifest.PlatformARM64,
	}

	src, err := resolveSource(a, manifest.PlatformAMD64, opts)
	if err != nil {
		t.Fatalf("resolveSource(amd64): %v", err)
	}
	if src.URL != srv.URL+"/amd64" {
		t.Fatalf("URL 交叉：got %s", src.URL)
	}
	if src.SHA256 != sha256hex(amd) {
		t.Fatalf("SHA 交叉：got %s want %s（amd64 归档被写成了 arm64 内容）", src.SHA256, sha256hex(amd))
	}
}
