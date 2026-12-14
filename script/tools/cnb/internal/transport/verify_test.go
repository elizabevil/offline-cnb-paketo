package transport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// payloadSHA256 是 "payload" 的 sha256。
func payloadSHA256() string {
	sum := sha256.Sum256([]byte("payload"))
	return hex.EncodeToString(sum[:])
}

// Verify 要能区分"大小不符"与"哈希不符"，错误信息里带实际值。
func TestVerify(t *testing.T) {
	exp := Expect{SHA256: payloadSHA256(), Size: 7}

	t.Run("匹配", func(t *testing.T) {
		path := writeFile(t, "payload")
		if err := Verify(path, exp); err != nil {
			t.Fatalf("应匹配: %v", err)
		}
	})

	t.Run("大小不符", func(t *testing.T) {
		path := writeFile(t, "payload-longer")
		err := Verify(path, exp)
		if err == nil || !strings.Contains(err.Error(), "size") {
			t.Fatalf("应报大小不符: %v", err)
		}
	})

	t.Run("哈希不符", func(t *testing.T) {
		path := writeFile(t, "payloaX")
		err := Verify(path, Expect{SHA256: exp.SHA256})
		if err == nil || !strings.Contains(err.Error(), "sha256") {
			t.Fatalf("应报哈希不符: %v", err)
		}
	})

	t.Run("文件不存在", func(t *testing.T) {
		if err := Verify(t.TempDir()+"/missing", exp); err == nil {
			t.Fatal("不存在的文件应报错")
		}
	})
}

// 第一个源给的字节不对时，要继续试下一个源，并把"校验不符"记进失败原因。
func TestFetchSkipsBadChecksumAndUsesNextSource(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tampered"))
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer good.Close()

	cfg := DefaultConfig()
	cfg.Retries = 1
	cfg.Backoff = time.Millisecond
	dst := t.TempDir() + "/a.bin"
	res, err := Fetch(context.Background(), FetchOpts{
		Config: cfg, Sources: []string{bad.URL, good.URL}, Dest: dst,
		Expect: Expect{SHA256: payloadSHA256(), Size: 7},
	})
	if err != nil {
		t.Fatalf("第二个源应成功: %v", err)
	}
	if res.SHA256 != payloadSHA256() || res.Size != 7 {
		t.Fatalf("返回的哈希/大小不符: %+v", res)
	}
}

// 全部源失败时，错误里要列出每个源与各自的原因。
func TestFetchAllSourcesFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Retries = 1
	cfg.Backoff = time.Millisecond
	_, err := Fetch(context.Background(), FetchOpts{
		Config: cfg, Sources: []string{srv.URL + "/a", srv.URL + "/b"}, Dest: t.TempDir() + "/a.bin",
	})
	if err == nil {
		t.Fatal("全部失败应报错")
	}
	for _, want := range []string{"/a", "/b", "404"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误信息缺少 %q: %v", want, err)
		}
	}
}

// 没有校验条件时返回实际哈希，供调用方回填 lock。
func TestFetchWithoutExpectReturnsActualHash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Retries = 1
	cfg.Backoff = time.Millisecond
	res, err := Fetch(context.Background(), FetchOpts{
		Config: cfg, Sources: []string{srv.URL}, Dest: t.TempDir() + "/a.bin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.SHA256 != payloadSHA256() || res.Size != 7 {
		t.Fatalf("应返回实际哈希: %+v", res)
	}
}

func TestFetchNoSources(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Retries = 1
	cfg.Backoff = time.Millisecond
	if _, err := Fetch(context.Background(), FetchOpts{Config: cfg, Dest: t.TempDir() + "/a.bin"}); err == nil {
		t.Fatal("没有源应报错")
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := t.TempDir() + "/file"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
