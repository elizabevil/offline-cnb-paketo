package plan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"learn-cnb-paketo/tools/cnb/internal/errs"
	cnblog "learn-cnb-paketo/tools/cnb/internal/log"
)

// Result 是单个阶段的执行结果。
type Result struct {
	// Stage 是阶段名。
	Stage string
	// Duration 是执行耗时。
	Duration time.Duration
	// Skipped 表示该阶段被 --from / --until 跳过。
	Skipped bool
	// Err 是失败原因（nil 表示成功）。
	Err error
}

// Run 执行该阶段：先确认引用的上游产物就位，再运行命令。
//
// 阶段自己知道要跑什么（argv / workdir / env / timeout）、依赖什么
// （InputPaths），所以执行是它自己的事。
func (s Stage) Run(ctx context.Context) Result {
	start := time.Now()
	res := Result{Stage: s.Name}
	if len(s.Argv) == 0 {
		res.Err = &errs.Missing{What: "stage argv"}
		return res
	}
	// 该阶段引用的上游产物必须就位：缺失或校验和不符都算这一步的错，
	// 不让脚本自己去撞"文件不存在"。
	if issues := CheckInputs(s.InputPaths); len(issues) > 0 {
		for _, issue := range issues {
			switch issue.Kind {
			case InputMissing, InputChecksum:
				res.Err = errs.Wrap("input "+issue.ID, errors.New(issue.Message()))
			default:
				cnblog.Info("input unchecked", "input", issue.ID, "reason", issue.Message())
			}
		}
		if res.Err != nil {
			res.Duration = time.Since(start)
			return res
		}
	}

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, s.Argv[0], s.Argv[1:]...)
	cmd.Dir = s.Workdir
	cmd.Env = append(os.Environ(), s.Env...)
	// 子进程直接继承本进程的 stdout/stderr：构建输出应当原样透出。
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cnblog.Info("stage start", "stage", s.Name, "argv", len(s.Argv), "workdir", s.Workdir)
	if err := cmd.Run(); err != nil {
		res.Err = errs.Wrap("run "+s.Name, err)
	}
	res.Duration = time.Since(start)
	return res
}

// RunOptions 是执行选项。
type RunOptions struct {
	// From 从指定阶段开始（跳过之前的阶段）；为空表示从头执行。
	From string
	// Until 执行到指定阶段（含）为止；为空表示执行到末尾。
	Until string
}

// Run 按计划顺序执行阶段，返回每个阶段的结果。
// 任一阶段失败且未声明 continueOnError 时立即返回错误。
//
// 计划知道自己的阶段与顺序，所以执行计划是它自己的事；阶段怎么执行由
// Stage.Run 负责，这里只管顺序、跳过与失败汇总。
func (p *Plan) Run(ctx context.Context, opts RunOptions) ([]Result, error) {
	startIdx, err := p.indexOf(opts.From)
	if err != nil {
		return nil, err
	}
	stopIdx := len(p.Stages) - 1
	if opts.Until != "" {
		if stopIdx, err = p.indexOf(opts.Until); err != nil {
			return nil, err
		}
	}
	results := make([]Result, 0, len(p.Stages))
	failed := 0
	for i, st := range p.Stages {
		if i < startIdx {
			results = append(results, Result{Stage: st.Name, Skipped: true})
			cnblog.Info("stage skipped", "stage", st.Name, "reason", "before --from")
			continue
		}
		if i > stopIdx {
			results = append(results, Result{Stage: st.Name, Skipped: true})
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
func (p *Plan) indexOf(name string) (int, error) {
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
