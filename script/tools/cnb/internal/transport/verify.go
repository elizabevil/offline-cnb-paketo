package transport

import (
	"context"
	"errors"
	"fmt"
	"os"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// Expect 是下载后要满足的校验条件；零值表示不校验（由调用方回填哈希）。
type Expect struct {
	SHA256 string
	Size   int64
}

// IsZero 表示没有校验条件。
func (e Expect) IsZero() bool { return e.SHA256 == "" && e.Size == 0 }

// String 用于日志与错误信息。
func (e Expect) String() string {
	if e.IsZero() {
		return "any"
	}
	return fmt.Sprintf("sha256=%s size=%d", e.SHA256, e.Size)
}

// Verify 校验文件的大小与 sha256；匹配返回 nil，否则说明差异。
//
// 文件不存在也返回错误（调用方按"不匹配"处理）。
func Verify(path string, exp Expect) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if exp.Size > 0 && st.Size() != exp.Size {
		return fmt.Errorf("size %d != %d", st.Size(), exp.Size)
	}
	if exp.SHA256 == "" {
		return nil
	}
	got, _, err := fsutil.SHA256Size(path)
	if err != nil {
		return err
	}
	if got != exp.SHA256 {
		return fmt.Errorf("sha256 %s != %s", got, exp.SHA256)
	}
	return nil
}

// FetchOpts 是一次下载的参数。
type FetchOpts struct {
	// Config 是传输配置（超时 / 重试 / 退避 / 代理 / 请求头）。
	Config Config
	// Sources 是候选地址，按顺序尝试。
	Sources []string
	// Dest 是落盘路径；下载过程用 .part 临时文件。
	Dest string
	// Expect 是校验条件；零值表示不校验。
	Expect Expect
}

// Result 是下载结果。
type Result struct {
	SHA256 string
	Size   int64
}

// Fetch 下载：第一个"下成功且校验通过"的源胜出。
//
// 全部源失败时返回汇总错误，其中每个源带各自的失败原因
// （网络错误、HTTP 状态、校验不符）。
func Fetch(ctx context.Context, opts FetchOpts) (Result, error) {
	if len(opts.Sources) == 0 {
		return Result{}, errors.New("no sources")
	}
	var srcErrs SourceErrors
	for _, src := range opts.Sources {
		if err := opts.Config.Download(ctx, src, opts.Dest); err != nil {
			srcErrs.Add(src, err)
			continue
		}
		if err := Verify(opts.Dest, opts.Expect); err != nil {
			srcErrs.Add(src, err)
			continue
		}
		sha, size, err := fsutil.SHA256Size(opts.Dest)
		if err != nil {
			return Result{}, err
		}
		return Result{SHA256: sha, Size: size}, nil
	}
	return Result{}, fmt.Errorf("all sources failed%s", &srcErrs)
}
