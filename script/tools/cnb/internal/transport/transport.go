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

// Download downloads src to dest; a failed attempt leaves no .part behind.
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
			return os.Rename(tmp, dest)
		}
		lastErr = err
		if !retryable {
			break
		}
	}
	_ = os.Remove(tmp)
	return lastErr
}

// fetchOnce 单次下载；返回是否可重试。
func (c *Config) fetchOnce(ctx context.Context, client *http.Client, src, dest string) (bool, error) {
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
	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode >= 500:
		return true, fmt.Errorf("http %s", resp.Status)
	default:
		return false, fmt.Errorf("http %s", resp.Status)
	}

	out, err := os.Create(dest)
	if err != nil {
		return false, err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		_ = out.Close()
		return true, err
	}
	return false, out.Close()
}
