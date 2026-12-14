package buildpack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// LayerTypes 对应 layer.toml 的 [types] 段。
type LayerTypes struct {
	Launch bool
	Build  bool
	Cache  bool
}

// Any 报告是否至少声明了一种类型（CNB 要求层至少有一个类型）。
func (t LayerTypes) Any() bool { return t.Launch || t.Build || t.Cache }

// EnvMode 是 layer env 文件的种类（对应 <name>.<mode> 后缀）。
const (
	EnvModeSet      = ""         // <layer>/env/<NAME>
	EnvModePrepend  = "prepend"  // <layer>/env/<NAME>.prepend
	EnvModeAppend   = "append"   // <layer>/env/<NAME>.append
	EnvModeDefault  = "default"  // <layer>/env/<NAME>.default
	EnvModeOverride = "override" // <layer>/env/<NAME>.override
	EnvModeDelim    = "delim"    // <layer>/env/<NAME>.delim
)

var (
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	envModes       = map[string]bool{
		EnvModeSet: true, EnvModePrepend: true, EnvModeAppend: true,
		EnvModeDefault: true, EnvModeOverride: true, EnvModeDelim: true,
	}
)

// EnvEntry 是一条要写进 <layer>/env/ 的环境变量配置。
type EnvEntry struct {
	Name  string
	Value string
	Mode  string
}

// LayerSpec 描述一个层的协议产物：layer.toml 的 [types] 与 env/ 下的文件。
type LayerSpec struct {
	Dir   string
	Types LayerTypes
	Env   []EnvEntry
}

// Write 写层目录、<layer>.toml 与 <layer>/env/*。
//
// 这些文件的命名与语义由 CNB buildpack spec 固定（见 layers 规范）：
//   - <layers>/<buildpack-id>/<layer>.toml 的 [types]
//   - <layers>/<buildpack-id>/<layer>/env/<NAME>[.<mode>]
//
// 环境变量文件内容按原文写入，**不带结尾换行**（spec 只取文件内容作为值）。
func (spec LayerSpec) Write() error {
	dir := filepath.Clean(strings.TrimSpace(spec.Dir))
	if dir == "" || dir == "." || dir == string(filepath.Separator) {
		return fmt.Errorf("layer 目录非法: %q", spec.Dir)
	}
	if !spec.Types.Any() {
		return fmt.Errorf("layer 至少要声明一种类型（launch/build/cache）: %s", dir)
	}
	for _, e := range spec.Env {
		if !envNamePattern.MatchString(e.Name) {
			return fmt.Errorf("环境变量名非法: %q", e.Name)
		}
		if !envModes[e.Mode] {
			return fmt.Errorf("环境变量 %s 的 mode 非法: %q", e.Name, e.Mode)
		}
	}
	if err := os.MkdirAll(dir, fsutil.DirMode); err != nil {
		return err
	}
	envDir := filepath.Join(dir, "env")
	if len(spec.Env) > 0 {
		if err := os.MkdirAll(envDir, fsutil.DirMode); err != nil {
			return err
		}
	}
	for _, e := range spec.Env {
		name := e.Name
		if e.Mode != EnvModeSet {
			name += "." + e.Mode
		}
		if err := os.WriteFile(filepath.Join(envDir, name), []byte(e.Value), fsutil.FileMode); err != nil {
			return err
		}
	}
	return os.WriteFile(dir+".toml", []byte(spec.Types.toml()), fsutil.FileMode)
}

func (t LayerTypes) toml() string {
	return fmt.Sprintf("[types]\nlaunch = %t\nbuild = %t\ncache = %t\n", t.Launch, t.Build, t.Cache)
}

// ParseEnvEntry 解析 "KEY=VALUE"（值里允许再出现 '='）。
func ParseEnvEntry(arg, mode string) (EnvEntry, error) {
	key, value, ok := strings.Cut(arg, "=")
	if !ok || strings.TrimSpace(key) == "" {
		return EnvEntry{}, fmt.Errorf("环境变量必须是 KEY=VALUE 形式: %q", arg)
	}
	return EnvEntry{Name: strings.TrimSpace(key), Value: value, Mode: mode}, nil
}

// ParseLayerTypes 解析 "launch,build,cache"。
func ParseLayerTypes(arg string) (LayerTypes, error) {
	var t LayerTypes
	for raw := range strings.SplitSeq(arg, ",") {
		switch strings.TrimSpace(raw) {
		case "":
			continue
		case "launch":
			t.Launch = true
		case "build":
			t.Build = true
		case "cache":
			t.Cache = true
		default:
			return LayerTypes{}, fmt.Errorf("未知的层类型 %q（可选 launch/build/cache）", raw)
		}
	}
	if !t.Any() {
		return LayerTypes{}, errors.New("--types 不能为空（可选 launch/build/cache）")
	}
	return t, nil
}
