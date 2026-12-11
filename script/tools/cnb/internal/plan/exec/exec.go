// Package exec 按计划顺序执行阶段。
package exec

import (
	"context"
	"fmt"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	cnblog "learn-cnb-paketo/tools/cnb/internal/log"
	"learn-cnb-paketo/tools/cnb/internal/plan"
)

// Options 是执行选项。
type Options struct {
	// From 从指定阶段开始（跳过之前的阶段）；为空表示从头执行。
	From string
	// Until 执行到指定阶段（含）为止；为空表示执行到末尾。
	Until string
}

// Run 按计划顺序执行阶段，返回每个阶段的结果。
// 任一阶段失败且未声明 continueOnError 时立即返回错误。
//
// 阶段怎么执行由 plan.Stage.Run 负责；这里只管顺序、跳过与失败汇总。
func Run(ctx context.Context, p *plan.Plan, opts Options) ([]plan.Result, error) {
	startIdx, err := indexOf(p, opts.From)
	if err != nil {
		return nil, err
	}
	stopIdx := len(p.Stages) - 1
	if opts.Until != "" {
		if stopIdx, err = indexOf(p, opts.Until); err != nil {
			return nil, err
		}
	}
	results := make([]plan.Result, 0, len(p.Stages))
	failed := 0
	for i, st := range p.Stages {
		if i < startIdx {
			results = append(results, plan.Result{Stage: st.Name, Skipped: true})
			cnblog.Info("stage skipped", "stage", st.Name, "reason", "before --from")
			continue
		}
		if i > stopIdx {
			results = append(results, plan.Result{Stage: st.Name, Skipped: true})
			cnblog.Info("stage skipped", "stage", st.Name, "reason", "after --until")
			continue
		}
		res := st.Run(ctx)
		results = append(results, res)
		if res.Err != nil {
			failed++
			cnblog.Error("stage failed", "stage", st.Name, "err", res.Err)
			if !st.ContinueOnError {
				return results, fmt.Errorf("stage %s failed: %w", st.Name, res.Err)
			}
		}
	}
	if failed > 0 {
		return results, fmt.Errorf("%d stage(s) failed", failed)
	}
	return results, nil
}

// indexOf 返回阶段名对应的下标；name 为空时返回 0。
func indexOf(p *plan.Plan, name string) (int, error) {
	if name == "" {
		return 0, nil
	}
	for i, st := range p.Stages {
		if st.Name == name {
			return i, nil
		}
	}
	names := make([]string, 0, len(p.Stages))
	for _, st := range p.Stages {
		names = append(names, st.Name)
	}
	return 0, &errs.NotFound{Kind: "stage", Ref: name, Known: names}
}
