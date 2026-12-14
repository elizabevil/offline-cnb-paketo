package archive

// Options 控制解包行为。
type Options struct {
	// Strip 去掉前 N 层目录。
	Strip int
	// Include 是解包白名单（通配符）；为空表示全部。
	Include []string
	// MaxBytes 是解包写出的字节上限；0 表示用 DefaultMaxBytes（1 GiB）。
	//
	// 防解压炸弹：压缩包可以用极小的输入膨胀到写满磁盘。
	MaxBytes int64
}
