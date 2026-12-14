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

// Fetch 按 sources 顺序下载到 dest：第一个下成功且校验通过的源胜出。
//
// 返回实际写入文件的 (sha256, size)。全部源失败时返回汇总后的错误，
// 其中每个源带各自的失败原因（网络错误、HTTP 状态、校验不符）。
func (c Config) Fetch(ctx context.Context, sources []string, dest string, exp Expect) (string, int64, error) {
	if len(sources) == 0 {
		return "", 0, errors.New("no sources")
	}
	var srcErrs SourceErrors
	for _, src := range sources {
		if err := c.Download(ctx, src, dest); err != nil {
			srcErrs.Add(src, err)
			continue
		}
		if err := Verify(dest, exp); err != nil {
			srcErrs.Add(src, err)
			continue
		}
		sha, size, err := fsutil.SHA256Size(dest)
		if err != nil {
			return "", 0, err
		}
		return sha, size, nil
	}
	return "", 0, fmt.Errorf("all sources failed%s", &srcErrs)
}
