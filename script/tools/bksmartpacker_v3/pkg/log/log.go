// Package log 提供简单分级日志。
package log

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"

	"bksmartpacker/pkg/env"

	"github.com/fatih/color"
	"github.com/mattn/go-isatty"
)

// handler 输出与 slog.TextHandler 相同的字段，但 msg 不做转义，
// 以便直接使用 color 字符串函数（ANSI 不会被 \x1b 转义）。
type handler struct {
	level slog.Level
	mu    sync.Mutex
	w     io.Writer
}

func (h *handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	var b bytes.Buffer
	b.WriteString(`time="`)
	b.WriteString(r.Time.Format("2006-01-02 15:04:05"))
	b.WriteString(`" level=`)
	b.WriteString(r.Level.String())
	b.WriteString(" msg=")
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		b.WriteByte(' ')
		b.WriteString(a.Key)
		b.WriteByte('=')
		b.WriteString(formatValue(a.Value))
		return true
	})
	b.WriteByte('\n')
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.w.Write(b.Bytes())
	return err
}

func (h *handler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *handler) WithGroup(_ string) slog.Handler      { return h }

func formatValue(v slog.Value) string {
	var s string
	if v.Kind() == slog.KindAny {
		if err, ok := v.Any().(error); ok {
			s = err.Error()
		} else {
			s = fmt.Sprintf("%+v", v.Any())
		}
	} else {
		s = v.String()
	}
	if s == "" || strings.ContainsAny(s, " \t\n\"") {
		return strconv.Quote(s)
	}
	return s
}

// init 统一日志级别与输出；BKS_LOG_LEVEL 支持 debug/info/warn/error。
func init() {
	level := slog.LevelInfo
	if v := strings.TrimSpace(os.Getenv(env.LogLevel)); v != "" {
		if err := level.UnmarshalText([]byte(v)); err != nil {
			level = slog.LevelInfo
		}
	}
	if os.Getenv(env.NoColor) != "" || !isatty.IsTerminal(os.Stderr.Fd()) {
		color.NoColor = true
	}
	slog.SetDefault(slog.New(&handler{level: level, w: os.Stderr}))
}

// Info 输出 info 日志（青色）。
func Info(msg string, args ...any) { slog.Info(color.GreenString(msg), args...) }

// Warn 输出 warning 日志（黄色）。
func Warn(msg string, args ...any) { slog.Warn(color.HiYellowString(msg), args...) }

// Error 输出 error 日志（红色）。
func Error(msg string, args ...any) { slog.Error(color.HiRedString(msg), args...) }

// Debug 输出 debug 日志（灰色）。
func Debug(msg string, args ...any) { slog.Debug(color.HiBlackString(msg), args...) }
