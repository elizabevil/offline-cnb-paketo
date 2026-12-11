package plan

import (
	"maps"
	"os"
	"slices"
	"strings"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// 输入产物的问题类别。
const (
	// InputMissing 表示文件不存在（上游未产出，或 from 路径写错）。
	InputMissing = "missing"
	// InputChecksum 表示 .sha256 与实际内容不符。
	InputChecksum = "checksum"
	// InputNoChecksum 表示没有 .sha256，跳过校验。
	InputNoChecksum = "no-checksum"
)

// InputIssue 是对一个输入产物的检查结果。
type InputIssue struct {
	// ID 是输入 id。
	ID string
	// Path 是产物绝对路径。
	Path string
	// Kind 是问题类别（InputMissing / InputChecksum / InputNoChecksum）。
	Kind string
	// Want 是 .sha256 里记录的哈希（InputChecksum 时有值）。
	Want string
	// Got 是实际算出的哈希（InputChecksum 时有值）。
	Got string
}

// Message 返回面向人的说明。
func (i InputIssue) Message() string {
	switch i.Kind {
	case InputMissing:
		return "referenced file does not exist: " + i.Path + " (upstream artifact not produced, or the from path is wrong)"
	case InputChecksum:
		return "checksum mismatch: " + i.Path + " (want " + i.Want + ", got " + i.Got + ")"
	case InputNoChecksum:
		return "no " + i.Path + ".sha256; checksum not verified"
	}
	return i.Path
}

// CheckInputs 检查给定的一组输入产物（input id → 绝对路径）。
//
// 只检查调用方给出的那些：阶段只登记自己引用到的输入，
// 没引用就不会被"上游产物缺失"阻塞。
func CheckInputs(paths map[string]string) []InputIssue {
	var out []InputIssue
	for _, id := range slices.Sorted(maps.Keys(paths)) {
		path := paths[id]
		if path == "" {
			continue
		}
		out = append(out, checkInput(id, path)...)
	}
	return out
}

// checkInput 检查单个输入产物：存在性 + （有 .sha256 时）校验和。
func checkInput(id, path string) []InputIssue {
	if _, err := os.Stat(path); err != nil {
		return []InputIssue{{ID: id, Path: path, Kind: InputMissing}}
	}
	sumFile := path + ".sha256"
	data, err := os.ReadFile(sumFile)
	if err != nil {
		return []InputIssue{{ID: id, Path: path, Kind: InputNoChecksum}}
	}
	want := strings.Fields(string(data))
	if len(want) == 0 {
		return []InputIssue{{ID: id, Path: path, Kind: InputNoChecksum}}
	}
	got, err := fsutil.SHA256(path)
	if err != nil {
		return []InputIssue{{ID: id, Path: path, Kind: InputNoChecksum}}
	}
	if got != want[0] {
		return []InputIssue{{ID: id, Path: path, Kind: InputChecksum, Want: want[0], Got: got}}
	}
	return nil
}
