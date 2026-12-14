// Package transport downloads material archives over HTTP.
//
// It knows nothing about manifests, locks, bundle layout or unpacking: callers
// supply a URL and a destination path.
package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// defaultBackoff 是物料下载重试的退避间隔。
const defaultBackoff = 2 * time.Second

// Config controls HTTP downloads; the zero value falls back to DefaultConfig.
type Config struct {
	// Timeout 是单次请求的超时（含传输）。
	Timeout time.Duration
	// Retries 是可重试错误的最大尝试次数。
	Retries int
	// Backoff 是指数退避的基准时长。
	Backoff time.Duration
	// Proxy 为显式代理地址；为空时沿用环境变量（HTTPS_PROXY 等）。
	Proxy string
	// Headers 是附加请求头（如私有仓库令牌）。
	Headers map[string]string
	// UserAgent 是请求标识。
	UserAgent string
}

// DefaultConfig 返回带全部默认值的配置；下载配置应由它构造。
func DefaultConfig() Config {
	return Config{
		Timeout:   2 * time.Minute,
		Retries:   3,
		Backoff:   defaultBackoff,
		UserAgent: "cnb-materials/1",
	}
}

// validate 检查必填项：零值 Config 没有超时与重试，静默兜底只会掩盖配置错误。
func (c *Config) validate() error {
	if c.Timeout <= 0 {
		return errors.New("transport: timeout not set; build the config with DefaultConfig()")
	}
	if c.Retries <= 0 {
		return errors.New("transport: retries not set; build the config with DefaultConfig()")
	}
	if c.Backoff <= 0 {
		return errors.New("transport: backoff not set; build the config with DefaultConfig()")
	}
	return nil
}

// client 构造 http.Client；显式 Proxy 优先于环境变量。
func (c *Config) client() (*http.Client, error) {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("default transport is %T, want *http.Transport", http.DefaultTransport)
	}
	transport := base.Clone()
	if c.Proxy != "" {
		u, err := url.Parse(c.Proxy)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy %q: %w", c.Proxy, err)
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Timeout: c.Timeout, Transport: transport}, nil
}

// Download 下载 src 到 dest，支持断点续传。
//
// 下载过程写 dest+".part"，重试用 Range 接着下；断点信息存 ".part.meta"，
// 记录来源 URL 与 ETag/Last-Modified，源变了就从头来。失败时保留 .part
// （下次调用继续用），成功后改名并清理断点信息。
//
// 仅对网络错误与 5xx 重试；4xx 直接失败。
func (c *Config) Download(ctx context.Context, src, dest string) error {
	if err := c.validate(); err != nil {
		return err
	}
	client, err := c.client()
	if err != nil {
		return err
	}
	tmp := dest + ".part"
	var lastErr error
	for attempt := range c.Retries {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.Backoff << (attempt - 1)):
			}
		}
		retryable, err := c.fetchOnce(ctx, client, src, tmp)
		if err == nil {
			if err := fsutil.RemoveIfExists(resumeMetaPath(tmp)); err != nil {
				return err
			}
			return os.Rename(tmp, dest)
		}
		lastErr = err
		if !retryable {
			break
		}
	}
	return lastErr
}

// fetchOnce 单次下载；返回是否可重试。
func (c *Config) fetchOnce(ctx context.Context, client *http.Client, src, dest string) (bool, error) {
	metaPath := resumeMetaPath(dest)
	meta := readResumeMeta(metaPath)
	// 换了源：已有字节不能信，从头下
	if meta.URL != src {
		if err := fsutil.RemoveIfExists(dest); err != nil {
			return false, err
		}
		meta = resumeMeta{URL: src}
		if err := writeResumeMeta(metaPath, meta); err != nil {
			return false, err
		}
	}
	off := fsutil.Size(dest)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return false, err
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	if off > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", off))
		if meta.ETag != "" {
			// 资源变了服务端会返回 200 全量，我们就从头写
			req.Header.Set("If-Range", meta.ETag)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusRequestedRangeNotSatisfiable:
		// 存量已不小于远端大小：丢弃重下（比"猜它下完了"安全）
		if err := fsutil.RemoveIfExists(dest); err != nil {
			return false, err
		}
		return true, errors.New("range not satisfiable; restarting")
	case http.StatusPartialContent:
		return appendPartial(dest, resp, off)
	case http.StatusOK:
		return writeFull(dest, metaPath, src, resp)
	default:
		if resp.StatusCode >= 500 {
			return true, fmt.Errorf("http %s", resp.Status)
		}
		return false, fmt.Errorf("http %s", resp.Status)
	}
}

// appendPartial 把 206 的响应体追加到 .part，并校验区间起点与最终大小。
func appendPartial(dest string, resp *http.Response, off int64) (bool, error) {
	start, total, err := parseContentRange(resp.Header.Get("Content-Range"))
	if err != nil {
		return false, err
	}
	if start != off {
		// 服务端给的起点与本地不符：丢掉已下的部分
		if err := fsutil.RemoveIfExists(dest); err != nil {
			return false, err
		}
		return true, fmt.Errorf("content-range start %d != local %d; restarting", start, off)
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return false, err
	}
	written, err := io.Copy(out, resp.Body)
	if err != nil {
		_ = out.Close()
		return true, err
	}
	if err := out.Close(); err != nil {
		return true, err
	}
	if total > 0 {
		if got := off + written; got != total {
			return true, fmt.Errorf("incomplete: %d of %d bytes", got, total)
		}
	}
	return false, nil
}

// writeFull 把 200 的响应体整体写到 .part（覆盖已有部分），并记录断点信息。
func writeFull(dest, metaPath, src string, resp *http.Response) (bool, error) {
	out, err := os.Create(dest)
	if err != nil {
		return false, err
	}
	written, err := io.Copy(out, resp.Body)
	if err != nil {
		_ = out.Close()
		return true, err
	}
	if err := out.Close(); err != nil {
		return true, err
	}
	meta := resumeMeta{
		URL:          src,
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		Total:        resp.ContentLength,
	}
	if err := writeResumeMeta(metaPath, meta); err != nil {
		return false, err
	}
	if resp.ContentLength > 0 && written != resp.ContentLength {
		return true, fmt.Errorf("incomplete: %d of %d bytes", written, resp.ContentLength)
	}
	return false, nil
}
