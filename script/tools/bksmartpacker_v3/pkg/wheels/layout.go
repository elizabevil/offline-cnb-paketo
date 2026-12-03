package wheels

import (
	"path"
	"strings"
)

// Layout 决定分发文件在 local-<hash> 下的落点。换布局只换实现，
// 哈希与来源逻辑不受影响。
type Layout interface {
	Path(name string) string
}

// FlatLayout 把所有文件平铺在 local-<hash>/ 下。
type FlatLayout struct{}

// Path 返回文件名本身。
func (FlatLayout) Path(name string) string {
	return path.Base(name)
}

// ClassifiedLayout 是当前默认布局：wheel 按 tag 分类，源码包进 flat。
type ClassifiedLayout struct{}

// Path 返回分类后的相对路径。
func (ClassifiedLayout) Path(name string) string {
	if !strings.HasSuffix(name, wheelExt) {
		return path.Join(FlatDir, path.Base(name))
	}
	return classify(name)
}
