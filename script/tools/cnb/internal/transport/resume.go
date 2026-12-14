package transport

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/jsonx"
)

// resumeMetaSuffix 是断点信息的后缀；与 .part 同目录。
const resumeMetaSuffix = ".meta"

// resumeMeta 记录续传所需的远端标识。
//
// 资源变了就不能接着下：URL 不同、ETag/Last-Modified 不同都从头来。
type resumeMeta struct {
	URL          string `json:"url"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	Total        int64  `json:"total,omitempty"`
}

// resumeMetaPath 返回 .part 对应的断点信息路径。
func resumeMetaPath(part string) string { return part + resumeMetaSuffix }

// readResumeMeta 读取断点信息；文件不存在返回零值（不是错误）。
func readResumeMeta(path string) (resumeMeta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return resumeMeta{}, nil
		}
		return resumeMeta{}, err
	}
	var m resumeMeta
	if err := jsonx.Unmarshal(data, &m); err != nil {
		//nolint:nilerr // 断点信息坏了不影响下载：当作没有，从头下
		return resumeMeta{}, nil
	}
	return m, nil
}

// writeResumeMeta 保存断点信息。
func writeResumeMeta(path string, m resumeMeta) error {
	data, err := jsonx.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// fileSize 返回文件大小；不存在返回 0。
func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// parseContentRange 解析 "bytes <start>-<end>/<total>"。
func parseContentRange(v string) (start, total int64, err error) {
	rest, ok := strings.CutPrefix(v, "bytes ")
	if !ok {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	span, totalStr, ok := strings.Cut(rest, "/")
	if !ok {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	startStr, _, ok := strings.Cut(span, "-")
	if !ok {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	if start, err = strconv.ParseInt(strings.TrimSpace(startStr), 10, 64); err != nil {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	if totalStr == "*" {
		return start, 0, nil
	}
	if total, err = strconv.ParseInt(strings.TrimSpace(totalStr), 10, 64); err != nil {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	return start, total, nil
}

// removeIfExists 删除文件，忽略不存在。
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
