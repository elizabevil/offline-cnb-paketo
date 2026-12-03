package wheels

import "path"

// Layout 决定分发文件在 local-<hash> 下的落点。换布局只换实现，
// 哈希与来源逻辑不受影响。
type Layout interface {
	Path(name string) string
}

// FlatLayout 把所有文件平铺在 local-<hash>/ 下。
// wheel 与 sdist 同处一层，uv 按 wheel tag 自行筛选候选。
type FlatLayout struct{}

// Path 返回文件名本身。
func (FlatLayout) Path(name string) string {
	return path.Base(name)
}

// Name 返回布局标识。
func (FlatLayout) Name() string { return "flat" }
