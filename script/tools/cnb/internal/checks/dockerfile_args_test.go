package checks

import (
	"os"
	"path/filepath"
	"testing"
)

const sampleDockerfile = `
FROM debian:trixie-slim
ARG BASE_IMAGE
ENV CNB_USER_ID=1000
ARG BUNDLE_ARCH=linux-amd64
ARG APP_DIR=/app
ARG BP_GO_MIRROR=https://mirrors.aliyun.com/golang/
ARG TARGET_LIBC=gnu
ENV BP_GO_MIRROR=${BP_GO_MIRROR} \
    CNB_TARGET_LIBC=${TARGET_LIBC}
ENV PATH="/cnb/lifecycle:${PATH}"
`

func parseSample(t *testing.T) DockerfileArgs {
	t.Helper()
	return parseDockerfileArgs(sampleDockerfile)
}

func TestParseDockerfileArgs(t *testing.T) {
	df := parseSample(t)
	if !df.Args["BASE_IMAGE"].HasDefault || df.Args["BASE_IMAGE"].Default != "" {
		// BASE_IMAGE has no default at all
	}
	if df.Args["BASE_IMAGE"].HasDefault {
		t.Errorf("BASE_IMAGE must have no default")
	}
	if !df.Args["BUNDLE_ARCH"].HasDefault || df.Args["BUNDLE_ARCH"].Default != "linux-amd64" {
		t.Errorf("BUNDLE_ARCH = %+v", df.Args["BUNDLE_ARCH"])
	}
	if df.Envs["CNB_USER_ID"].Value != "1000" {
		t.Errorf("CNB_USER_ID = %q", df.Envs["CNB_USER_ID"].Value)
	}
	// Continuation lines are joined into one ENV instruction.
	if df.Envs["CNB_TARGET_LIBC"].Value != "${TARGET_LIBC}" {
		t.Errorf("CNB_TARGET_LIBC = %q", df.Envs["CNB_TARGET_LIBC"].Value)
	}
	if df.Envs["PATH"].Value != "/cnb/lifecycle:${PATH}" {
		t.Errorf("PATH = %q", df.Envs["PATH"].Value)
	}
}

func TestParseLegacyEnvForm(t *testing.T) {
	df := parseDockerfileArgs("FROM scratch\nENV GREETING hello world\n")
	if df.Envs["GREETING"].Value != "hello world" {
		t.Errorf("GREETING = %q", df.Envs["GREETING"].Value)
	}
}

func TestCheckBuildArgsExtraKey(t *testing.T) {
	df := parseSample(t)
	findings := df.ValidateBuildArgs(map[string]string{"BASE_IMAGE": "${variant.base}", "GHOST": "${target.arch}"})
	if len(findings) != 1 {
		t.Fatalf("findings = %v", findings)
	}
	if findings[0].Field != "build_args.GHOST" {
		t.Errorf("field = %q", findings[0].Field)
	}
}

func TestCheckBuildArgsMissingWithoutDefault(t *testing.T) {
	df := parseSample(t)
	findings := df.ValidateBuildArgs(map[string]string{"BUNDLE_ARCH": "${target.platform}"})
	if len(findings) != 1 {
		t.Fatalf("findings = %v", findings)
	}
	if findings[0].Field != "build_args.BASE_IMAGE" {
		t.Errorf("field = %q", findings[0].Field)
	}
}

func TestCheckBuildArgsAllowsUnpassedDefault(t *testing.T) {
	df := parseSample(t)
	findings := df.ValidateBuildArgs(map[string]string{"BASE_IMAGE": "${variant.base}"})
	if len(findings) != 0 {
		t.Fatalf("findings = %v", findings)
	}
}

func TestCheckBuildArgsRejectsLiteral(t *testing.T) {
	df := parseSample(t)
	findings := df.ValidateBuildArgs(map[string]string{"BASE_IMAGE": "debian:amd64"})
	if len(findings) != 1 {
		t.Fatalf("findings = %v", findings)
	}
	if findings[0].Field != "build_args.BASE_IMAGE" {
		t.Errorf("field = %q", findings[0].Field)
	}
}

func TestCheckEnvArgsAcceptsRegistry(t *testing.T) {
	df := parseSample(t)
	if findings := df.ValidateEnv(); len(findings) != 0 {
		t.Fatalf("findings = %v", findings)
	}
}

func TestCheckEnvArgsRejectsUnknownReference(t *testing.T) {
	df := parseDockerfileArgs("FROM scratch\nENV X=${NOPE}\n")
	findings := df.ValidateEnv()
	if len(findings) != 1 || findings[0].Field != "env.X" {
		t.Fatalf("findings = %v", findings)
	}
}

func TestCheckEnvArgsRejectsLiteralShadow(t *testing.T) {
	df := parseDockerfileArgs("FROM scratch\nARG BP_GO_MIRROR=https://a\nENV BP_GO_MIRROR=https://b\n")
	findings := df.ValidateEnv()
	if len(findings) != 1 || findings[0].Field != "env.BP_GO_MIRROR" {
		t.Fatalf("findings = %v", findings)
	}
}

func TestCheckEnvArgsRejectsUnregisteredRename(t *testing.T) {
	df := parseDockerfileArgs("FROM scratch\nARG TARGET_LIBC=gnu\nENV CNB_LIBC=${TARGET_LIBC}\n")
	findings := df.ValidateEnv()
	if len(findings) != 1 || findings[0].Field != "env.CNB_LIBC" {
		t.Fatalf("findings = %v", findings)
	}
}

func TestCheckEnvArgsIgnoresImageCapability(t *testing.T) {
	df := parseDockerfileArgs("FROM scratch\nENV CNB_USER_ID=1000\nENV PATH=\"/cnb/lifecycle:${PATH}\"\n")
	if findings := df.ValidateEnv(); len(findings) != 0 {
		t.Fatalf("findings = %v", findings)
	}
}

func TestStagingContext(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "docker")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(dir, ".build", "buildpacks")
	if err := os.MkdirAll(filepath.Dir(staged), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path string
		want bool
	}{
		{existing, false},
		{staged, true},
		{filepath.Join(dir, "docker", "missing"), false},
	}
	for _, c := range cases {
		if got := stagingContext(c.path); got != c.want {
			t.Errorf("stagingContext(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}
