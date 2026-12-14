package materials

import (
	"os"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// archiveMatches 校验归档的哈希与大小是否与期望一致。
func archiveMatches(path, want string, wantSize int64) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		//nolint:nilerr // 文件不存在 = 不匹配（不是错误）
		return false, nil
	}
	if wantSize > 0 && st.Size() != wantSize {
		return false, nil
	}
	got, _, err := fsutil.SHA256Size(path)
	if err != nil {
		return false, err
	}
	return got == want, nil
}
