package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetchRetriesTransient(t *testing.T) {
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		tries++
		if tries < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Retries = 3
	cfg.Backoff = time.Millisecond
	dst := filepath.Join(t.TempDir(), "a.bin")
	if err := cfg.Download(context.Background(), srv.URL, dst); err != nil {
		t.Fatalf("应重试后成功: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "payload" {
		t.Fatalf("内容不符: %q err=%v", got, err)
	}
	if tries != 3 {
		t.Fatalf("期望 3 次尝试，实际 %d", tries)
	}
}

func TestFetchDoesNotRetry4xx(t *testing.T) {
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		tries++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Retries = 5
	cfg.Backoff = time.Millisecond
	dst := filepath.Join(t.TempDir(), "a.bin")
	if err := cfg.Download(context.Background(), srv.URL, dst); err == nil {
		t.Fatal("404 应直接失败")
	}
	if tries != 1 {
		t.Fatalf("404 不应重试，实际 %d 次", tries)
	}
}

func TestSourceErrorsFormat(t *testing.T) {
	var e SourceErrors
	e.Add("https://a", os.ErrNotExist)
	e.Add("https://b", os.ErrPermission)
	got := e.String()
	for _, want := range []string{"https://a", "https://b", "not exist", "permission"} {
		if !contains(got, want) {
			t.Fatalf("错误信息缺少 %q: %s", want, got)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// 零值 Config 不该被静默兜底：没有超时与重试就是配置错误。
func TestZeroConfigIsRejected(t *testing.T) {
	var cfg Config
	err := cfg.Download(context.Background(), "https://example.invalid/x", filepath.Join(t.TempDir(), "a"))
	if err == nil {
		t.Fatal("零值 Config 应报错")
	}
	if !contains(err.Error(), "DefaultConfig") {
		t.Errorf("错误信息应指出构造方式: %v", err)
	}
}
