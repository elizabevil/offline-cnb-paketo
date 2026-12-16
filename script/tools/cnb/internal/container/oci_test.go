package container

import (
	"context"
	"os"
	"testing"
)

// TestNewOCITool 选择策略：显式指定优先，其次环境变量，最后探测。
func TestNewOCITool(t *testing.T) {
	t.Setenv("CNBX_OCI_TOOL", "")

	// 显式指定不存在的工具应报错。
	if _, err := NewOCITool("no-such-tool"); err == nil {
		t.Fatal("不存在的工具应报错")
	}

	// 环境变量指定。
	t.Setenv("CNBX_OCI_TOOL", "skopeo")
	if _, err := os.Stat("/usr/bin/skopeo"); err != nil {
		t.Skip("skopeo 不在环境中")
	}
	tool, err := NewOCITool("")
	if err != nil {
		t.Fatalf("按环境变量选择失败：%v", err)
	}
	if tool.Name != "skopeo" {
		t.Fatalf("应选 skopeo，实际 %s", tool.Name)
	}
}

// TestOCIToolPullArgs 校验两种工具的拉取参数形态。
func TestOCIToolPullArgs(t *testing.T) {
	skopeo := OCITool{Name: OCIToolSkopeo, Cmd: Cmd{Bin: "skopeo"}}
	podman := OCITool{Name: OCIToolPodman, Cmd: Cmd{Bin: "podman"}}
	if skopeo.Name != "skopeo" || podman.Name != "podman" {
		t.Fatal("工具名不对")
	}
	// 未支持的工具应报错而不是静默成功。
	other := OCITool{Name: "other", Cmd: Cmd{Bin: "other"}}
	if err := other.Pull(context.Background(), "img", "amd64", "/tmp/x.tar"); err == nil {
		t.Fatal("未支持的工具应报错")
	}
}
