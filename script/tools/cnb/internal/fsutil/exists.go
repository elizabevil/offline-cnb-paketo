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

// ExistsOrErr 报告路径是否存在：不存在返回 false, nil；其它错误（如权限）原样返回。
//
// 需要区分"没有这个文件"与"读不了这个文件"时用它；只关心有无时用 Exists。
func ExistsOrErr(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// RemoveIfExists 删除文件；不存在视为成功。
func RemoveIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
