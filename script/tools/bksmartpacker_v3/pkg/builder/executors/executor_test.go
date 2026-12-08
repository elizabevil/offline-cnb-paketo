package executors

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"bksmartpacker/pkg/container"
)

func newOptionsTestExecutor(t *testing.T, cfg container.Config) *ContainerExecutor {
	t.Helper()
	ws, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	return &ContainerExecutor{runtime: cfg, workspace: ws}
}

func TestBuildRunOptionsAddsCache(t *testing.T) {
	e := newOptionsTestExecutor(t, container.Config{
		Cache: container.Cache{HostPath: "/tmp/cache", ContainerPath: "/layers/cache"},
	})
	opts := e.buildRunOptions(buildInput{})
	if !hasEnv(opts.Env, "CNB_CACHE_DIR=/layers/cache") {
		t.Fatalf("cache env missing: %v", opts.Env)
	}
	if !hasMount(opts.Mounts, "/tmp/cache", "/layers/cache") {
		t.Fatalf("cache mount missing: %v", opts.Mounts)
	}
}

func TestBuildRunOptionsDoesNotDuplicateCacheMount(t *testing.T) {
	e := newOptionsTestExecutor(t, container.Config{
		Cache:           container.Cache{HostPath: "/tmp/cache", ContainerPath: "/layers/cache"},
		ExtraMounts:     []string{"--mount", "type=bind,source=/custom,target=/layers/cache"},
		ExtraMountSpecs: []container.Mount{{Type: container.MountTypeBind, Source: "/custom", Target: "/layers/cache"}},
	})
	opts := e.buildRunOptions(buildInput{})
	var count int
	for _, m := range opts.Mounts {
		if m.Target == "/layers/cache" {
			count++
		}
	}
	if count != 0 {
		t.Fatalf("cache mount should be skipped, mounts=%v", opts.Mounts)
	}
}

func TestBuildRunOptionsExportModes(t *testing.T) {
	in := buildInput{Name: "default", ArchiveName: "default.tar"}

	layout := newOptionsTestExecutor(t, container.Config{ExportMode: container.ExportLayout}).buildRunOptions(in)
	if !hasEnv(layout.Env, "CNB_EXPORT_MODE=layout") {
		t.Fatalf("layout mode missing: %v", layout.Env)
	}
	if !hasEnvPrefix(layout.Env, "CNB_LAYER_ARCHIVE=") {
		t.Fatalf("layout should set layer archive: %v", layout.Env)
	}

	daemon := newOptionsTestExecutor(t, container.Config{ExportMode: container.ExportDaemon}).buildRunOptions(in)
	if !hasEnv(daemon.Env, "CNB_EXPORT_MODE=daemon") {
		t.Fatalf("daemon mode missing: %v", daemon.Env)
	}
	if hasEnvPrefix(daemon.Env, "CNB_LAYER_ARCHIVE=") {
		t.Fatalf("daemon should not set layer archive: %v", daemon.Env)
	}
}

func TestBuildRunOptionsManagedSocket(t *testing.T) {
	cfg := container.Config{
		Driver: container.DriverManaged,
		Inner:  container.RuntimeConfig{Socket: "/tmp/inner.sock"},
	}
	opts := newOptionsTestExecutor(t, cfg).buildRunOptions(buildInput{Name: "default", ArchiveName: "default.tar"})
	if !hasMount(opts.Mounts, "/tmp/inner.sock", "/var/run/docker.sock") {
		t.Fatalf("inner socket mount missing: %v", opts.Mounts)
	}
	if !hasEnv(opts.Env, "DOCKER_HOST="+container.DockerHostURL) {
		t.Fatalf("docker host env missing: %v", opts.Env)
	}
}

func TestValidateRuntimeManagedRequiresSocket(t *testing.T) {
	e := &ContainerExecutor{runtime: container.Config{
		Driver: container.DriverManaged,
		Inner:  container.RuntimeConfig{Socket: filepath.Join(t.TempDir(), "missing.sock")},
	}}
	if err := e.validateRuntime(context.Background()); err == nil {
		t.Fatal("expected missing managed socket error")
	}
}

func TestEnsureRuntimeHostIsNoop(t *testing.T) {
	e := &ContainerExecutor{runtime: container.Config{Driver: container.DriverHost}}
	if err := e.ensureRuntime(context.Background()); err != nil {
		t.Fatal(err)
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

func hasEnv(env []string, want string) bool {
	return slices.Contains(env, want)
}

func hasEnvPrefix(env []string, prefix string) bool {
	for _, v := range env {
		if strings.HasPrefix(v, prefix) {
			return true
		}
	}
	return false
}

func hasMount(mounts []container.Mount, source, target string) bool {
	return slices.ContainsFunc(mounts, func(m container.Mount) bool {
		return m.Source == source && m.Target == target
	})
}

func TestWheelsDirMountsReadOnly(t *testing.T) {
	wheelsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(wheelsDir, "foo-1.0-py3-none-any.whl"), []byte("wheel"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := &ContainerExecutor{runtime: container.Config{
		Platform:  "linux-amd64",
		Cache:     container.Cache{HostPath: t.TempDir(), ContainerPath: "/layers/cache"},
		WheelsDir: wheelsDir,
	}}
	if err := e.prepareWheels(); err != nil {
		t.Fatal(err)
	}
	if e.wheelsDir != wheelsDir {
		t.Fatalf("wheelsDir = %q", e.wheelsDir)
	}
	e.workspace = &Workspace{Host: t.TempDir(), Container: "/cnb/work"}
	opts := e.buildRunOptions(buildInput{Name: "t", RunName: "t", OutputImage: "x", RequiredBuildpacks: "y"})
	if !hasMount(opts.Mounts, wheelsDir, "/cnb/share/wheels") {
		t.Fatalf("缺少 wheel 只读挂载: %v", opts.Mounts)
	}
	if !hasEnv(opts.Env, "BKS_PY_WHEELS_ROOT=/cnb/share/wheels") {
		t.Fatalf("缺少 BKS_PY_WHEELS_ROOT: %v", opts.Env)
	}
}

func TestWheelsDirMissing(t *testing.T) {
	e := &ContainerExecutor{runtime: container.Config{WheelsDir: filepath.Join(t.TempDir(), "nope")}}
	if err := e.prepareWheels(); err == nil {
		t.Fatal("不存在的 BKS_WHEELS_DIR 应当报错")
	}
}
