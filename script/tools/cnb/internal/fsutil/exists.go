package fsutil

import (
	"errors"
	"os"
)

// Exists 判断路径是否存在（不区分文件与目录）。
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// DirExists 判断路径是否存在且为目录。
func DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// RemoveIfExists 删除文件；不存在视为成功。
func RemoveIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
