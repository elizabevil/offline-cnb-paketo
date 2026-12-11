package pipeline

import (
	"slices"
	"testing"
)

// 协议拼在 command 之后的 cnb 参数，其子命令同样受白名单约束：
// 镜像产出虽然不声明 args，但拼出来的仍是 cnb 调用。
func TestOutputCommandsAreWhitelisted(t *testing.T) {
	for _, args := range [][]string{ImageBuildArgs(), ImageSaveArgs()} {
		if len(args) == 0 {
			t.Fatal("cnb 参数不能为空")
		}
		if !slices.Contains(StageCommands(), args[0]) {
			t.Errorf("cnb 子命令 %q 不在白名单 %v 内", args[0], StageCommands())
		}
	}
}

// ValidateOutputCommands 不应报错（白名单与协议拼的参数一致）。
func TestValidateOutputCommands(t *testing.T) {
	if errs := ValidateOutputCommands(); len(errs) > 0 {
		t.Fatalf("协议拼出的 cnb 参数应通过白名单校验: %v", errs)
	}
}
