package plan

import (
	"context"
	"strings"
	"testing"
)

func mkPlan(stages ...Stage) *Plan {
	for i := range stages {
		if stages[i].Timeout == 0 {
			stages[i].Timeout = DefaultTimeout
		}
	}
	return &Plan{Stages: stages}
}

func TestRunSuccess(t *testing.T) {
	p := mkPlan(
		Stage{Name: "a", Argv: []string{"true"}, Workdir: "."},
		Stage{Name: "b", Argv: []string{"true"}, Workdir: "."},
	)
	res, err := p.Run(context.Background(), RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Err != nil || res[1].Err != nil {
		t.Fatalf("结果不符: %+v", res)
	}
}

func TestRunStopsOnFailure(t *testing.T) {
	p := mkPlan(
		Stage{Name: "a", Argv: []string{"false"}, Workdir: "."},
		Stage{Name: "b", Argv: []string{"true"}, Workdir: "."},
	)
	_, err := p.Run(context.Background(), RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "stage a failed") {
		t.Fatalf("应报 stage a 失败: %v", err)
	}
}

func TestRunContinueOnError(t *testing.T) {
	p := mkPlan(
		Stage{Name: "a", Argv: []string{"false"}, Workdir: ".", ContinueOnError: true},
		Stage{Name: "b", Argv: []string{"true"}, Workdir: "."},
	)
	res, err := p.Run(context.Background(), RunOptions{})
	if err == nil {
		t.Fatal("最终应返回失败计数")
	}
	if len(res) != 2 || res[1].Err != nil || res[1].Skipped {
		t.Fatalf("后续阶段应继续执行: %+v", res)
	}
}

func TestRunFrom(t *testing.T) {
	p := mkPlan(
		Stage{Name: "a", Argv: []string{"false"}, Workdir: "."},
		Stage{Name: "b", Argv: []string{"true"}, Workdir: "."},
	)
	res, err := p.Run(context.Background(), RunOptions{From: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if !res[0].Skipped || res[1].Skipped {
		t.Fatalf("--from 跳过逻辑错误: %+v", res)
	}
}

func TestRunFromUnknown(t *testing.T) {
	p := mkPlan(Stage{Name: "a", Argv: []string{"true"}, Workdir: "."})
	if _, err := p.Run(context.Background(), RunOptions{From: "nope"}); err == nil {
		t.Fatal("未知 stage 应报错")
	}
}

// Stage 没声明 Timeout 时用默认上限：0 会传给 WithTimeout，导致阶段"立即超时"。
func TestRunUsesDefaultTimeoutWhenUnset(t *testing.T) {
	st := Stage{Name: "a", Argv: []string{"true"}, Workdir: "."}
	res := st.Run(context.Background())
	if res.Err != nil {
		t.Fatalf("Timeout 为 0 时不该立即超时: %v", res.Err)
	}
}
