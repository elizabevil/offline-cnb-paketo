package archive

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// 包格式常量。
const (
	FormatDeb = "deb"
	FormatRPM = "rpm"
	FormatAPK = "apk"
)

// ExtractPackageFile 从 deb/rpm/apk 中取指定 basename 的文件到 dest。
// 依赖系统工具：deb 用 dpkg-deb，rpm 用 rpm2cpio+cpio，apk 用 tar。
func ExtractPackageFile(pkg, dest, basename, format string) error {
	tmp, err := os.MkdirTemp("", "cnb-pkg-")
	if err != nil {
		return err
	}
	// 临时目录仅用于解包，删除失败不影响结果。
	defer func() { _ = os.RemoveAll(tmp) }()

	switch format {
	case FormatDeb:
		if _, err := exec.LookPath("dpkg-deb"); err != nil {
			return errors.New("deb package requires dpkg-deb")
		}
		cmd := exec.Command("dpkg-deb", "-x", pkg, tmp)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("dpkg-deb: %w: %s", err, strings.TrimSpace(string(out)))
		}
	case FormatRPM:
		rpm2cpio, err := exec.LookPath("rpm2cpio")
		if err != nil {
			return errors.New("rpm package requires rpm2cpio")
		}
		cpio, err := exec.LookPath("cpio")
		if err != nil {
			return errors.New("rpm package requires cpio")
		}
		cmd := exec.Command("sh", "-c", fmt.Sprintf(`%q | %q -idm --quiet --no-absolute-filenames`, rpm2cpio, cpio), "sh", pkg)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("rpm2cpio: %w: %s", err, strings.TrimSpace(string(out)))
		}
	case FormatAPK:
		if _, err := ExtractTarGz(pkg, tmp, Options{}); err != nil {
			return fmt.Errorf("apk extract: %w", err)
		}
	default:
		return fmt.Errorf("unsupported package format %q", format)
	}

	var found string
	var foundSize int64 = -1
	// deb/rpm 由外部工具解包，拿不到流式计数；按解出的累计大小兜底检查。
	b := newBudget(Options{})
	err = filepath.Walk(tmp, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if addErr := b.add(info.Size()); addErr != nil {
			return addErr
		}
		if filepath.Base(path) == basename && info.Size() > foundSize {
			found = path
			foundSize = info.Size()
		}
		return nil
	})
	if err != nil {
		return err
	}
	if found == "" {
		return fmt.Errorf("%s not found in %s", basename, pkg)
	}
	if err := os.MkdirAll(filepath.Dir(dest), fsutil.DirMode); err != nil {
		return err
	}
	return fsutil.CopyExec(found, dest)
}
