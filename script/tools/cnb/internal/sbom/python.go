package sbom

import (
	"bufio"
	"fmt"
	"learn-cnb-paketo/tools/cnb/internal/fsutil"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// sitePackagesName 是 Python 依赖目录名。
	sitePackagesName = "site-packages"
	// distInfoSuffix 是已安装分发的元数据目录后缀。
	distInfoSuffix = ".dist-info"
	// metadataFileName 是分发元数据文件名。
	metadataFileName = "METADATA"
	// maxLicenseTextLen 超过此长度的 License 字段视为许可证正文。
	maxLicenseTextLen = 100
	// osiLicensePrefix 是 OSI 许可证 classifier 前缀。
	osiLicensePrefix = "License :: OSI Approved :: "
)

var spdxIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

// commonSingleTokenIDs 是无连字符/点号的常用 SPDX 标识。
var commonSingleTokenIDs = map[string]bool{
	"MIT": true, "ISC": true, "Unlicense": true, "WTFPL": true,
	"Zlib": true, "NCSA": true, "X11": true, "Vim": true,
	"curl": true, "blessing": true,
}

// CollectPython 从 virtualenv 的 dist-info 元数据生成组件清单。
func CollectPython(venv string) (Document, error) {
	info, err := os.Stat(venv)
	if err != nil {
		return Document{}, fmt.Errorf("venv %s: %w", venv, err)
	}
	if !info.IsDir() {
		return Document{}, fmt.Errorf("venv %s: not a directory", venv)
	}
	dirs, err := sitePackages(venv)
	if err != nil {
		return Document{}, err
	}
	var comps []Component
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return Document{}, fmt.Errorf("read %s: %w", dir, err)
		}
		for _, e := range entries {
			if !e.IsDir() || !strings.HasSuffix(e.Name(), distInfoSuffix) {
				continue
			}
			// 单个分发元数据损坏时跳过，不因一个包失败整层 SBOM。
			if c, ok := readDistInfo(filepath.Join(dir, e.Name())); ok {
				comps = append(comps, c)
			}
		}
	}
	return NewDocument(comps...), nil
}

// sitePackages 找出 venv 下全部 site-packages 目录（兼容 lib 与 lib64）。
func sitePackages(venv string) ([]string, error) {
	if filepath.Base(venv) == sitePackagesName {
		return []string{venv}, nil
	}
	patterns := []string{
		filepath.Join(venv, "lib", "python*", sitePackagesName),
		filepath.Join(venv, "lib64", "python*", sitePackagesName),
	}
	var out []string
	seen := make(map[string]bool)
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		for _, dir := range matches {
			if seen[dir] {
				continue
			}
			// glob 命中后目录可能消失；无法确认是目录时跳过即可。
			if fsutil.DirExists(dir) {
				seen[dir] = true
				out = append(out, dir)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no site-packages under %s", venv)
	}
	sort.Strings(out)
	return out, nil
}

// readDistInfo 解析一个 *.dist-info 目录的 METADATA。
func readDistInfo(dir string) (Component, bool) {
	f, err := os.Open(filepath.Join(dir, metadataFileName))
	if err != nil {
		return Component{}, false
	}
	// 只读元数据；Close 失败不影响已解析结果。
	defer func() { _ = f.Close() }()
	header, err := textproto.NewReader(bufio.NewReader(f)).ReadMIMEHeader()
	if err != nil {
		return Component{}, false
	}
	name := header.Get("Name")
	version := header.Get("Version")
	if name == "" || version == "" {
		return Component{}, false
	}
	purl := PypiPURL(name, version)
	c := Component{
		Type:    TypeLibrary,
		BOMRef:  purl,
		Name:    name,
		Version: version,
		PURL:    purl,
	}
	if lic, ok := pythonLicense(header); ok {
		c.Licenses = []License{{License: lic}}
	}
	return c, true
}

// pythonLicense 依次从 License-Expression、License、Classifier 提取许可证。
func pythonLicense(header textproto.MIMEHeader) (LicenseID, bool) {
	if expr := strings.TrimSpace(header.Get("License-Expression")); expr != "" {
		return licenseFromText(expr)
	}
	if lic := strings.TrimSpace(header.Get("License")); lic != "" && !strings.EqualFold(lic, "UNKNOWN") {
		// 过长的 License 字段通常是整段许可证正文，不适合当作名称。
		if len(lic) <= maxLicenseTextLen {
			return licenseFromText(lic)
		}
	}
	for _, classifier := range header.Values("Classifier") {
		if name, ok := strings.CutPrefix(classifier, osiLicensePrefix); ok {
			return LicenseID{Name: strings.TrimSpace(name)}, true
		}
	}
	return LicenseID{}, false
}

// licenseFromText 在文本形如 SPDX 标识时用 id，否则保留为 name。
func licenseFromText(text string) (LicenseID, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return LicenseID{}, false
	}
	if isSPDXID(text) {
		return LicenseID{ID: text}, true
	}
	return LicenseID{Name: text}, true
}

// isSPDXID 用保守规则识别 SPDX 标识：拒绝 "+" 与表达式，
// 无连字符/点号的短标识只接受常见白名单（如 MIT）。
func isSPDXID(text string) bool {
	if !spdxIDPattern.MatchString(text) {
		return false
	}
	return strings.ContainsAny(text, "-.") || commonSingleTokenIDs[text]
}
