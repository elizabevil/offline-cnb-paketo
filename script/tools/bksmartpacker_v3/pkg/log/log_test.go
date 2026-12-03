package log

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestFormatValueErrorOmitsStack(t *testing.T) {
	err := errors.New("build failed: exit status 1")
	got := formatValue(slog.AnyValue(err))
	if strings.Contains(got, "goroutine") || strings.Contains(got, "executor.go") {
		t.Fatalf("error should be formatted without stack: %q", got)
	}
	if !strings.Contains(got, "build failed") {
		t.Fatalf("error message missing: %q", got)
	}
}
