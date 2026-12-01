package container

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Cmd 执行外部 CLI，不使用 shell 拼接。
type Cmd struct {
	Bin     string
	Timeout time.Duration
}

// Result 是一次命令结果。
type Result struct {
	Stdout []byte
	Stderr []byte
}

// Run 执行 argv 并返回结果；非零退出码返回 ExitError。
func (c Cmd) Run(ctx context.Context, args ...string) (Result, error) {
	return c.RunWithInput(ctx, nil, args...)
}

// RunWithInput 执行 argv，stdin 可为 nil。
func (c Cmd) RunWithInput(ctx context.Context, stdin io.Reader, args ...string) (Result, error) {
	if c.Bin == "" {
		return Result{}, errors.New("container: empty cli")
	}
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	res := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err != nil {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return res, &ExitError{CLI: c.Bin, Args: args, Code: ee.ExitCode(), Stderr: strings.TrimSpace(stderr.String())}
		}
		return res, fmt.Errorf("%s: %w", c.Bin, err)
	}
	return res, nil
}

// RunStream 执行 argv 并把 stdout/stderr 直接写给调用方，适合长任务。
func (c Cmd) RunStream(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	if c.Bin == "" {
		return errors.New("container: empty cli")
	}
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err != nil {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return &ExitError{CLI: c.Bin, Args: args, Code: ee.ExitCode()}
		}
		return fmt.Errorf("%s: %w", c.Bin, err)
	}
	return nil
}

// ExitError 保留 CLI 退出码与 stderr。
type ExitError struct {
	CLI    string
	Args   []string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	return e.CLI + ": exit " + strconv.Itoa(e.Code) + ": " + e.Stderr
}
