package buildconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/buildconfig"
)

func TestCheckRejectsBadEntries(t *testing.T) {
	f := &buildconfig.Config{Var: []buildconfig.Var{
		{Name: "bad-name", Description: "x", Owner: "tool", Readers: []string{"all"}},
		{Name: "BP_GO_VERSION", Description: "", Owner: "nobody", Readers: nil},
		{Name: "BP_GO_VERSION", Description: "dup", Owner: "tool", Readers: []string{"all"}},
		{Name: "UV_INDEX_URL", Description: "x", Owner: "tool", Readers: []string{"Bad Name"}},
		{Name: "BP_PIP_FIND_LINKS", Description: "x", Owner: "paketo-official", Readers: []string{"all"},
			Aliases: []string{"UV_INDEX_URL"}},
	}}
	got := strings.Join(Check(f), "\n")
	for _, want := range []string{"invalid name", "description required", "invalid owner",
		"duplicate name", "readers required", "invalid reader", "conflicts with a registered name"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺 %q:\n%s", want, got)
		}
	}
}

func TestCheckAcceptsValidEntry(t *testing.T) {
	f := &buildconfig.Config{Var: []buildconfig.Var{
		{Name: "BP_GO_VERSION", Description: "Go SDK", Owner: "paketo-official",
			Readers: []string{"go-dist"}, Aliases: []string{"BP_GO_SDK_VERSION"}},
		{Name: "CNB_PLATFORM_API", Description: "api", Owner: "cnb-spec",
			Readers: []string{"cnb", "lifecycle"}},
	}}
	if errs := Check(f); len(errs) > 0 {
		t.Fatalf("应合法: %v", errs)
	}
}

func TestCheckReaders(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "buildpacks", "paketo", "go-dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &buildconfig.Config{Var: []buildconfig.Var{
		{Name: "A", Description: "x", Owner: "tool", Readers: []string{"go-dist"}},
		{Name: "B", Description: "x", Owner: "tool", Readers: []string{"nope"}},
		{Name: "C", Description: "x", Owner: "tool", Readers: []string{"cnb", "lifecycle", "all"}},
	}}
	got := strings.Join(CheckReaders(repo, f), "\n")
	if strings.Contains(got, "A") || strings.Contains(got, "C") {
		t.Errorf("不该报已存在/特殊值:\n%s", got)
	}
	if !strings.Contains(got, "reader nope not found") {
		t.Errorf("该报不存在的 reader:\n%s", got)
	}
}

func TestCheckScriptRefs(t *testing.T) {
	repo := t.TempDir()
	bp := filepath.Join(repo, "buildpacks", "paketo", "go-dist", "bin")
	common := filepath.Join(repo, "buildpacks", "paketo", "common")
	if err := os.MkdirAll(bp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(common, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"INTERNAL=1\n" +
		"for LOOP_VAR in a b; do echo \"$LOOP_VAR\"; done\n" +
		"echo \"${BP_GO_VERSION:-1.24}\" \"$HOME\" \"$INTERNAL\" \"$UV_BIN\"\n" +
		"echo \"${NOT_REGISTERED_VAR}\"\n"
	if err := os.WriteFile(filepath.Join(bp, "build"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(common, "lib.sh"), []byte("echo \"$ALSO_MISSING\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	f := &buildconfig.Config{Var: []buildconfig.Var{
		{Name: "BP_GO_VERSION", Description: "x", Owner: "paketo-official", Readers: []string{"go-dist"}},
	}}
	got := strings.Join(CheckScriptRefs(repo, f), "\n")
	if !strings.Contains(got, "NOT_REGISTERED_VAR") {
		t.Errorf("bin 里未登记的引用应报错:\n%s", got)
	}
	if !strings.Contains(got, "ALSO_MISSING") {
		t.Errorf("common 里未登记的引用应报错:\n%s", got)
	}
	for _, ok := range []string{"HOME", "BP_GO_VERSION", "INTERNAL", "LOOP_VAR"} {
		if strings.Contains(got, ok) {
			t.Errorf("%s 不该报（shell 内置 / 已登记 / 脚本内赋值）:\n%s", ok, got)
		}
	}
}
