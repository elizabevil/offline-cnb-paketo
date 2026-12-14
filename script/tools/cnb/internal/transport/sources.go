package transport

import (
	"fmt"
	"strings"
)

// SourceErrors 汇总每个下载源的具体失败原因。
type SourceErrors []string

// Add records one source's failure.
func (s *SourceErrors) Add(url string, err error) {
	*s = append(*s, fmt.Sprintf("\n  - %s: %v", url, err))
}

func (s *SourceErrors) String() string {
	if s == nil || len(*s) == 0 {
		return ""
	}
	return strings.Join(*s, "")
}
