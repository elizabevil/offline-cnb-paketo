package transport

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// payload 是 20 字节，便于切成两段。
const resumePayload = "0123456789abcdefghij"

// 续传：本地已有前 10 字节时发 Range（带 If-Range），服务端回 206 补完。
func TestDownloadResumesFromPart(t *testing.T) {
	var sawRange, sawIfRange string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRange = r.Header.Get("Range")
		sawIfRange = r.Header.Get("If-Range")
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 10-%d/%d", len(resumePayload)-1, len(resumePayload)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte(resumePayload[10:]))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.bin")
	part := dest + ".part"
	if err := os.WriteFile(part, []byte(resumePayload[:10]), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeResumeMeta(resumeMetaPath(part), resumeMeta{URL: srv.URL, ETag: `"v1"`}); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	if err := cfg.Download(context.Background(), srv.URL, dest); err != nil {
		t.Fatalf("续传应成功: %v", err)
	}
	if sawRange != "bytes=10-" {
		t.Errorf("Range = %q, want bytes=10-", sawRange)
	}
	if sawIfRange != `"v1"` {
		t.Errorf("If-Range = %q, want \"v1\"", sawIfRange)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != resumePayload {
		t.Fatalf("内容不完整: %q err=%v", got, err)
	}
	if _, err := os.Stat(resumeMetaPath(part)); !os.IsNotExist(err) {
		t.Error("成功后应清理 .part.meta")
	}
}

// 服务端不支持 Range（回 200）时，从头覆盖写，不能把两段拼起来。
func TestDownloadRestartsWhenServerIgnoresRange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"v2"`)
		_, _ = w.Write([]byte(resumePayload))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.bin")
	part := dest + ".part"
	if err := os.WriteFile(part, []byte("XXXXXXXXXX"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeResumeMeta(resumeMetaPath(part), resumeMeta{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	if err := cfg.Download(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != resumePayload {
		t.Fatalf("应整体重写: %q", got)
	}
}

// 换了下载源：已有 .part 属于别的源，不能续，必须从头下。
func TestDownloadRestartsWhenSourceChanges(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			t.Errorf("换源后不该带 Range: %q", r.Header.Get("Range"))
		}
		_, _ = w.Write([]byte(resumePayload))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.bin")
	part := dest + ".part"
	if err := os.WriteFile(part, []byte("XXXXXXXXXX"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 断点信息记的是另一个源
	if err := writeResumeMeta(resumeMetaPath(part), resumeMeta{URL: "https://other.example/x"}); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	if err := cfg.Download(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != resumePayload {
		t.Fatalf("换源应整体重下: %q", got)
	}
}

// 416（本地已有部分不小于远端）后重来一次，最终能下完。
func TestDownloadHandles416(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		_, _ = w.Write([]byte(resumePayload))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.bin")
	part := dest + ".part"
	// 比远端还"大"
	if err := os.WriteFile(part, []byte("this-is-way-too-long-for-the-payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeResumeMeta(resumeMetaPath(part), resumeMeta{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.Retries = 3
	cfg.Backoff = time.Millisecond
	if err := cfg.Download(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != resumePayload {
		t.Fatalf("416 后应重下: %q", got)
	}
}

// 重试用尽后保留 .part 与断点信息，供下次调用继续。
func TestDownloadKeepsPartOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "a.bin")
	part := dest + ".part"
	if err := os.WriteFile(part, []byte(resumePayload[:5]), 0o644); err != nil {
		t.Fatal(err)
	}
	// 断点信息与来源一致，已有字节才会被复用
	if err := writeResumeMeta(resumeMetaPath(part), resumeMeta{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.Retries = 2
	cfg.Backoff = time.Millisecond
	if err := cfg.Download(context.Background(), srv.URL, dest); err == nil {
		t.Fatal("应失败")
	}
	if _, err := os.Stat(part); err != nil {
		t.Errorf("失败后应保留 .part: %v", err)
	}
	if got := fileSize(part); got != 5 {
		t.Errorf(".part 大小被改动: %d", got)
	}
}

func TestParseContentRange(t *testing.T) {
	cases := []struct {
		in    string
		start int64
		total int64
		ok    bool
	}{
		{"bytes 10-19/20", 10, 20, true},
		{"bytes 0-0/1", 0, 1, true},
		{"bytes 5-9/*", 5, 0, true},
		{"chunks 5-9/20", 0, 0, false},
		{"bytes 5-9", 0, 0, false},
	}
	for _, c := range cases {
		start, total, err := parseContentRange(c.in)
		if c.ok != (err == nil) {
			t.Errorf("%q: err = %v, want ok=%v", c.in, err, c.ok)
			continue
		}
		if c.ok && (start != c.start || total != c.total) {
			t.Errorf("%q = (%d,%d), want (%d,%d)", c.in, start, total, c.start, c.total)
		}
	}
}

// 坏的断点信息当没有处理：不阻断下载。
func TestBrokenResumeMetaIsIgnored(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(resumeMetaPath(dest+".part"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := readResumeMeta(resumeMetaPath(dest + ".part"))
	if err != nil {
		t.Fatalf("坏信息不该报错: %v", err)
	}
	if meta.URL != "" {
		t.Errorf("应返回零值: %+v", meta)
	}
}
