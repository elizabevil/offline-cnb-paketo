package plan

import (
	"context"
	"errors"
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

	cctx, cancel := context.WithTimeout(ctx, s.Timeout)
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
