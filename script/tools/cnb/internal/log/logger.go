package log

import (
	"io"
	"log/slog"
	"strings"
)

// 日志级别名。
const (
	LevelDebug = "debug"
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// NewLogger 构建统一格式的 slog 日志器。
func NewLogger(w io.Writer, level string) *slog.Logger {
	return slog.New(NewCompactHandler(w, ParseLevel(level)))
}

// ParseLevel 把级别名转为 slog.Level，未知值按 info 处理。
func ParseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case LevelDebug:
		return slog.LevelDebug
	case LevelWarn:
		return slog.LevelWarn
	case LevelError:
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Default 返回进程级日志器。
func Default() *slog.Logger { return slog.Default() }

// SetDefault 设置进程级日志器。
func SetDefault(logger *slog.Logger) { slog.SetDefault(logger) }

// Info 输出 info 日志。
func Info(msg string, args ...any) { slog.Info(msg, args...) }

// Warn 输出 warn 日志。
func Warn(msg string, args ...any) { slog.Warn(msg, args...) }

// Error 输出 error 日志。
func Error(msg string, args ...any) { slog.Error(msg, args...) }

// Debug 输出 debug 日志。
func Debug(msg string, args ...any) { slog.Debug(msg, args...) }
