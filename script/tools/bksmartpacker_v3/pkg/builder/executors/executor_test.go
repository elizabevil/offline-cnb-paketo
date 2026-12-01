package executors

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"bksmartpacker/pkg/container"
	"bksmartpacker/pkg/plan"
)

func TestBuildArgsAddsCache(t *testing.T) {
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.Close() }()
	e := &ContainerExecutor{runtime: container.Config{
		Cache: container.Cache{HostPath: "/tmp/cache", ContainerPath: "/layers/cache"},
	}, workspace: ws}
	args := e.buildArgs(buildInput{})
	if !contains(args, "type=bind,source=/tmp/cache,target=/layers/cache") {
		t.Fatalf("cache mount missing: %v", args)
	}
	if !contains(args, "CNB_CACHE_DIR=/layers/cache") {
		t.Fatalf("cache env missing: %v", args)
	}
}

func TestBuildArgsDoesNotDuplicateCacheMount(t *testing.T) {
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.Close() }()
	e := &ContainerExecutor{runtime: container.Config{
		Cache:       container.Cache{HostPath: "/tmp/cache", ContainerPath: "/layers/cache"},
		ExtraMounts: []string{"--mount", "type=bind,source=/custom,target=/layers/cache"},
	}, workspace: ws}
	args := e.buildArgs(buildInput{})
	var count int
	for _, arg := range args {
		if strings.Contains(arg, "target=/layers/cache") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("cache mount count = %d, args=%v", count, args)
	}
}

func contains(values []string, want string) bool {
	return slices.Contains(values, want)
}

func TestEnsureRuntimeManagedRequiresSocket(t *testing.T) {
	e := &ContainerExecutor{runtime: container.Config{
		Driver: container.DriverManaged,
		Inner:  container.RuntimeConfig{Socket: filepath.Join(t.TempDir(), "missing.sock")},
	}}
	if err := e.ensureRuntime(context.Background()); err == nil {
		t.Fatal("expected missing managed socket error")
	}
}

func TestEnsureRuntimeHostIsNoop(t *testing.T) {
	e := &ContainerExecutor{runtime: container.Config{Driver: container.DriverHost}}
	if err := e.ensureRuntime(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestArgBuilder(t *testing.T) {
	a := newArgBuilder("run", "--rm")
	a.env("A", "1")
	a.bindMount("/host", "/container", true)
	a.option("--network", "host")
	got := a.args()
	want := []string{
		"run", "--rm",
		"-e", "A=1",
		"--mount", "type=bind,source=/host,target=/container,readonly",
		"--network", "host",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
}

func TestImageSaveArgs(t *testing.T) {
	got := imageSaveArgs(container.RuntimeConfig{Backend: container.BackendPodman}, container.ExportLayout, "/tmp/out.tar", "bk/app:1")
	want := []string{"image", "save", "--format", "oci-archive", "-o", "/tmp/out.tar", "bk/app:1"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
}

func TestDockerArchiveSaveArgs(t *testing.T) {
	got := dockerArchiveSaveArgs("/tmp/run-image.tar", "fake-cnb-runner:latest")
	want := []string{"image", "save", "-o", "/tmp/run-image.tar", "fake-cnb-runner:latest"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
}

func TestBuildContainerName(t *testing.T) {
	name := buildContainerName("app", "default")
	if !strings.HasPrefix(name, "cnb-build-app-default-") {
		t.Fatalf("name = %q", name)
	}
	if name == buildContainerName("app", "default") {
		t.Fatal("container names should be unique")
	}
}

func TestSidecarSpec(t *testing.T) {
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ws.Close() }()
	e := &ContainerExecutor{
		plan:      plan.BuildPlan{AppCode: "app"},
		workspace: ws,
		runtime: container.Config{
			Inner:        container.RuntimeConfig{Backend: container.BackendPodman},
			RuntimeImage: "runtime-pind:test",
			Cache:        container.Cache{HostPath: "/tmp/cache", ContainerPath: "/layers/cache"},
			Network:      "host",
		},
	}
	spec := e.sidecarSpec("sidecar")
	if spec.Name != "sidecar" || spec.Image != "runtime-pind:test" || !spec.Privileged {
		t.Fatalf("sidecar spec = %#v", spec)
	}
	if len(spec.Env) != 1 || spec.Env[0].Name != container.EnvRuntimeCache || spec.Env[0].Value != "/cnb/runtime" {
		t.Fatalf("sidecar env = %#v", spec.Env)
	}
	hasWorkspace, hasVolume := false, false
	for _, mount := range spec.Mounts {
		if mount.Type == "bind" && mount.Source == ws.Host && mount.Target == ws.Container {
			hasWorkspace = true
		}
		if mount.Type == "volume" && mount.Source == "cnb-runtime-podman" && mount.Target == "/cnb/runtime" {
			hasVolume = true
		}
	}
	if !hasWorkspace || !hasVolume {
		t.Fatalf("sidecar mounts = %#v", spec.Mounts)
	}
	args := spec.args()
	if !slices.Contains(args, "runtime-pind:test") || !slices.Contains(args, "--privileged") {
		t.Fatalf("sidecar args = %#v", args)
	}
}

func TestRuntimeHealthy(t *testing.T) {
	script := filepath.Join(t.TempDir(), "runtime-health.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := &ContainerExecutor{runtime: container.Config{Inner: container.RuntimeConfig{Binary: script, Socket: "/tmp/any.sock"}}}
	if !e.runtimeHealthy(context.Background()) {
		t.Fatal("healthy runtime should pass")
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if e.runtimeHealthy(context.Background()) {
		t.Fatal("failed runtime should not be healthy")
	}
}

func TestPlatformNormalization(t *testing.T) {
	if got := containerPlatform("linux-amd64"); got != "linux/amd64" {
		t.Fatalf("containerPlatform = %q", got)
	}
	if osName, arch := splitPlatform("linux-arm64"); osName != "linux" || arch != "arm64" {
		t.Fatalf("splitPlatform = %s/%s", osName, arch)
	}
}

type fakeRunner struct {
	calls [][]string
}

func (f *fakeRunner) Run(_ context.Context, binary string, args []string, _ io.Reader, _, _ io.Writer) error {
	f.calls = append(f.calls, append([]string{binary}, args...))
	return nil
}

func TestRunCommandUsesInjectedRunner(t *testing.T) {
	f := &fakeRunner{}
	e := &ContainerExecutor{runner: f}
	if err := e.runCommand(context.Background(), "podman", []string{"ps"}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0][0] != "podman" || f.calls[0][1] != "ps" {
		t.Fatalf("unexpected calls: %v", f.calls)
	}
}

func newArgsTestExecutor(t *testing.T, cfg container.Config) *ContainerExecutor {
	t.Helper()
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	return &ContainerExecutor{runtime: cfg, workspace: ws}
}

func TestBuildArgsExportModes(t *testing.T) {
	in := buildInput{Name: "default", ArchiveName: "default.tar"}

	layout := newArgsTestExecutor(t, container.Config{ExportMode: container.ExportLayout}).buildArgs(in)
	if !contains(layout, "CNB_EXPORT_MODE=layout") {
		t.Fatalf("layout mode missing: %v", layout)
	}
	if !containsPrefix(layout, "CNB_LAYER_ARCHIVE=") {
		t.Fatalf("layout should set layer archive: %v", layout)
	}

	daemon := newArgsTestExecutor(t, container.Config{ExportMode: container.ExportDaemon}).buildArgs(in)
	if !contains(daemon, "CNB_EXPORT_MODE=daemon") {
		t.Fatalf("daemon mode missing: %v", daemon)
	}
	if containsPrefix(daemon, "CNB_LAYER_ARCHIVE=") {
		t.Fatalf("daemon should not set layer archive: %v", daemon)
	}
}

func TestBuildArgsManagedSocket(t *testing.T) {
	cfg := container.Config{
		Driver: container.DriverManaged,
		Inner:  container.RuntimeConfig{Socket: "/tmp/inner.sock"},
	}
	args := newArgsTestExecutor(t, cfg).buildArgs(buildInput{Name: "default", ArchiveName: "default.tar"})
	if !contains(args, "type=bind,source=/tmp/inner.sock,target=/var/run/docker.sock") {
		t.Fatalf("inner socket mount missing: %v", args)
	}
	if !contains(args, "DOCKER_HOST="+container.DockerHostURL) {
		t.Fatalf("docker host env missing: %v", args)
	}
}

func containsPrefix(values []string, prefix string) bool {
	for _, v := range values {
		if strings.HasPrefix(v, prefix) {
			return true
		}
	}
	return false
}
