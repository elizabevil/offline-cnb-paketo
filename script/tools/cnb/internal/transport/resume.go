package transport

import (
	"fmt"
	"regexp"
	"strconv"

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

// readResumeMeta 读取断点信息；缺失或损坏都当没有（从头下，不是错误）。
func readResumeMeta(path string) resumeMeta {
	var m resumeMeta
	if err := jsonx.Read(path, &m); err != nil {
		return resumeMeta{}
	}
	return m
}

// writeResumeMeta 保存断点信息。
func writeResumeMeta(path string, m resumeMeta) error { return jsonx.Write(path, m) }

// contentRangeRe 匹配 "bytes <start>-<end>/<total>"（total 可为 *）。
var contentRangeRe = regexp.MustCompile(`^bytes (\d+)-(\d+)/(\d+|\*)$`)

// parseContentRange 解析 Content-Range；total 未知时返回 0。
func parseContentRange(v string) (start, total int64, err error) {
	m := contentRangeRe.FindStringSubmatch(v)
	if m == nil {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	if start, err = strconv.ParseInt(m[1], 10, 64); err != nil {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	if m[3] == "*" {
		return start, 0, nil
	}
	if total, err = strconv.ParseInt(m[3], 10, 64); err != nil {
		return 0, 0, fmt.Errorf("bad content-range %q", v)
	}
	return start, total, nil
}
