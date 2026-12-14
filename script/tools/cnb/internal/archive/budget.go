package archive

import (
	"io"
	"strconv"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// DefaultMaxBytes 是单次解包允许写出的默认上限（1 GiB）。
//
// 防解压炸弹：压缩包可以用极小的输入膨胀到写满磁盘。上限按**解压写出的
// 字节数**计算，与压缩后的大小无关。
const DefaultMaxBytes int64 = 1 << 30

// budget 是一次解包的字节预算。
type budget struct {
	max  int64
	used int64
}

// newBudget 按选项构造预算；MaxBytes <= 0 时用默认上限。
func newBudget(opts Options) *budget {
	limit := opts.MaxBytes
	if limit <= 0 {
		limit = DefaultMaxBytes
	}
	return &budget{max: limit}
}

// add 累计写出的字节数，超过上限返回错误。
func (b *budget) add(n int64) error {
	b.used += n
	if b.used > b.max {
		return b.exceeded()
	}
	return nil
}

// reader 包住 r：读出的字节计入预算，超出上限立即报错。
func (b *budget) reader(r io.Reader) io.Reader {
	return &budgetReader{r: r, b: b}
}

// exceeded 是超过预算的错误。
func (b *budget) exceeded() error {
	return &errs.Invalid{
		Field:  "archive size",
		Value:  humanBytes(b.max),
		Reason: "extracted output exceeds the limit (possible decompression bomb); raise Options.MaxBytes for a legitimate large archive",
	}
}

// budgetReader 是一个受预算约束的读取器。
type budgetReader struct {
	r io.Reader
	b *budget
}

// Read 实现 io.Reader。
func (r *budgetReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if addErr := r.b.add(int64(n)); addErr != nil {
		return n, addErr
	}
	return n, err
}

// humanBytes 把字节数渲染成 MiB / GiB（错误信息用）。
func humanBytes(n int64) string {
	switch {
	case n >= 1<<30 && n%(1<<30) == 0:
		return strconv.FormatInt(n>>30, 10) + " GiB"
	case n >= 1<<20:
		return strconv.FormatInt(n>>20, 10) + " MiB"
	default:
		return strconv.FormatInt(n, 10) + " bytes"
	}
}
