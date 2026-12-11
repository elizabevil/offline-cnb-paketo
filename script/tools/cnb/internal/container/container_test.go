package container

import "learn-cnb-paketo/tools/cnb/internal/fsutil"

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fakeCLI(t *testing.T, name string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "args")
	bin := filepath.Join(dir, name)
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + out + "\n"
	if err := os.WriteFile(bin, []byte(script), fsutil.ExecMode); err != nil {
		t.Fatal(err)
	}
	return bin, out
}

func readArgs(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestPodmanLoadUsesArgv(t *testing.T) {
	bin, out := fakeCLI(t, CLIPodman)
	p := &podman{cmd: Cmd{Bin: bin, Timeout: TestTimeout}}
	if err := p.Load(context.Background(), "/tmp/a b.tar"); err != nil {
		t.Fatal(err)
	}
	got := readArgs(t, out)
	want := []string{"load", "-i", "/tmp/a b.tar"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("args=%v want=%v", got, want)
	}
}

func TestPodmanRunFlags(t *testing.T) {
	bin, out := fakeCLI(t, CLIPodman)
	p := &podman{cmd: Cmd{Bin: bin, Timeout: TestTimeout}}
	err := p.Run(context.Background(), RunOptions{
		Image: "img", Name: "n", Platform: "linux/amd64", Privileged: true,
		Detach: true, Userns: "keep-id",
		Mounts: []Mount{{Source: "/a", Target: "/b", ReadOnly: true}},
		Env:    []string{"A=B"}, Command: []string{"sh", "-c", "echo hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := readArgs(t, out)
	if !slices.Contains(got, "--userns") || !slices.Contains(got, "keep-id") {
		t.Fatalf("missing userns: %v", got)
	}
	if !slices.Contains(got, "/a:/b:ro") {
		t.Fatalf("missing ro mount: %v", got)
	}
}

func TestDockerManifestUsesBuildx(t *testing.T) {
	bin, out := fakeCLI(t, CLIDocker)
	d := &docker{cmd: Cmd{Bin: bin, Timeout: TestTimeout}}
	if err := d.Manifest(context.Background(), ManifestOptions{Name: "m", Images: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	got := readArgs(t, out)
	if len(got) < 3 || got[0] != "buildx" || got[1] != "imagetools" {
		t.Fatalf("unexpected args: %v", got)
	}
}

func TestPodmanBuildUsesBuildContext(t *testing.T) {
	bin, out := fakeCLI(t, CLIPodman)
	p := &podman{cmd: Cmd{Bin: bin, Timeout: TestTimeout}}
	err := p.Build(context.Background(), BuildOptions{
		File: "Dockerfile", Tags: []string{"img:1"}, Platform: "linux/amd64",
		BuildArgs: []string{"A=B"}, BuildContexts: map[string]string{"bundle": "/b"}, Context: ".",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := readArgs(t, out)
	if !slices.Contains(got, "--build-context") || !slices.Contains(got, "bundle=/b") {
		t.Fatalf("missing build context: %v", got)
	}
	if !slices.Contains(got, "--platform") {
		t.Fatalf("missing platform: %v", got)
	}
}

func TestDockerBuildUsesBuildxLoad(t *testing.T) {
	bin, out := fakeCLI(t, CLIDocker)
	d := &docker{cmd: Cmd{Bin: bin, Timeout: TestTimeout}}
	err := d.Build(context.Background(), BuildOptions{
		File: "Dockerfile", Tags: []string{"img:1"},
		BuildContexts: map[string]string{"bundle": "/b"}, Context: ".",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := readArgs(t, out)
	if len(got) < 2 || got[0] != "buildx" || got[1] != "build" {
		t.Fatalf("unexpected args: %v", got)
	}
	if !slices.Contains(got, "--load") {
		t.Fatalf("missing --load: %v", got)
	}
}

// 三种编码（podman / docker / cnb）用同一套参数定义：同一个请求，参数名与
// 顺序一致，读一份就懂三份。
func TestEncodingsShareTheSameFlagVocabulary(t *testing.T) {
	o := BuildOptions{
		File:          "/ctx/Dockerfile",
		Tags:          []string{"demo:1"},
		Platform:      "linux/amd64",
		BuildArgs:     []string{"K=V"},
		BuildContexts: map[string]string{"bundle": "/b"},
		Context:       "/ctx",
	}
	podman := buildArgs(o)
	cnb := CNBBuildArgs("cnb", o)
	// cnb 多的只是 "image build" 与 --cli auto（选容器运行时），
	// 构建参数部分与 podman 完全一致。
	if got := cnb[5 : len(cnb)-1]; !slices.Equal(got, podman) {
		t.Errorf("cnb 编码 %v 与 podman 编码 %v 不一致", got, podman)
	}
	for _, want := range []string{"--file", "--tag", "--platform", "--build-arg", "--build-context"} {
		if !slices.Contains(cnb, want) {
			t.Errorf("cnb 编码缺少参数 %s: %v", want, cnb)
		}
	}
	// 构建上下文目录用位置参数（podman/docker 的做法）。
	if cnb[len(cnb)-1] != "/ctx" {
		t.Errorf("cnb 编码的上下文目录应是位置参数: %v", cnb)
	}
}
