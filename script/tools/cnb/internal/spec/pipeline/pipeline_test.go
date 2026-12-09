package pipeline

import (
	"strings"
	"testing"
)

func parse(t *testing.T, data string) *File {
	t.Helper()
	f, _, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

const minimalConfig = `
apiVersion = "cnb/v2"
kind = "Pipeline"

[metadata]
name = "demo"

[[project.targets]]
id = "amd64-debian-gnu"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
default = true

[base.debian]
multi_arch = false

[base.debian.platforms]
linux-amd64 = "debian:trixie-slim"

[variants.debian]
base = "debian"

[[images]]
id = "base"
component = "base"
mode = "produce"

[[stages]]
name = "base"
kind = "image"
image_id = "base"

[stages.image]
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
`

func TestValidateMinimal(t *testing.T) {
	f := parse(t, minimalConfig)
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

// wantDefaultError 断言 Validate 报出 default 数量错误。
func wantDefaultError(t *testing.T, data string) {
	t.Helper()
	errsOut := parse(t, data).Validate()
	for _, e := range errsOut {
		if strings.Contains(e.Error(), "exactly one target with default") {
			return
		}
	}
	t.Errorf("want default-contract error, got %v", errsOut)
}

func TestValidateRequiresOneDefault(t *testing.T) {
	wantDefaultError(t, strings.Replace(minimalConfig, "default = true\n", "", 1))
	wantDefaultError(t, minimalConfig+`
[[project.targets]]
id = "arm64-debian-gnu"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"
default = true
`)
}

func TestValidateRejectsV1(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v1"
kind = "Pipeline"
[metadata]
name = "demo"
`)
	errsOut := f.Validate()
	if len(errsOut) == 0 {
		t.Fatal("want error for cnb/v1")
	}
	if got := errsOut[0].Error(); got == "" {
		t.Fatal("empty error message")
	}
}

func TestBasePlatformKeys(t *testing.T) {
	f := parse(t, minimalConfig)
	b, ok := f.FindBase("debian")
	if !ok {
		t.Fatal("base debian not found")
	}
	if b.MultiArch {
		t.Error("MultiArch should be false")
	}
	if got := b.Platforms["linux-amd64"]; got != "debian:trixie-slim" {
		t.Errorf("platform value = %q", got)
	}
}

func TestBaseMultiArch(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[project.targets]]
id = "t"
platform = "linux-amd64"
variant = "distroless"
libc = "gnu"
[base.distroless]
multi_arch = true
image = "gcr.io/distroless/base-debian13"
[variants.distroless]
base = "distroless"
`)
	b, ok := f.FindBase("distroless")
	if !ok {
		t.Fatal("base not found")
	}
	if b.Image != "gcr.io/distroless/base-debian13" {
		t.Errorf("image = %q", b.Image)
	}
}

func TestValidateDuplicateTargetID(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[project.targets]]
id = "same"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
[[project.targets]]
id = "same"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"
[base.debian]
linux-amd64 = "a"
linux-arm64 = "b"
[variants.debian]
base = "debian"
[[stages]]
name = "s"
kind = "shell"
[stages.shell]
run = ["true"]
requires = ["a"]
`)
	errsOut := f.Validate()
	if len(errsOut) == 0 {
		t.Fatal("want duplicate target id error")
	}
}

func TestValidateNeedsCycle(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[project.targets]]
id = "t"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
[base.debian]
linux-amd64 = "a"
[variants.debian]
base = "debian"
[[stages]]
name = "a"
needs = ["b"]
kind = "shell"
[stages.shell]
run = ["true"]
requires = ["a"]
[[stages]]
name = "b"
needs = ["a"]
kind = "shell"
[stages.shell]
run = ["true"]
requires = ["a"]
`)
	errsOut := f.Validate()
	if len(errsOut) == 0 {
		t.Fatal("want cycle error")
	}
}

func TestValidateShellRequiresFiles(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[project.targets]]
id = "t"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
[base.debian]
linux-amd64 = "a"
[variants.debian]
base = "debian"
[[stages]]
name = "s"
kind = "shell"
[stages.shell]
run = ["true"]
`)
	errsOut := f.Validate()
	if len(errsOut) == 0 {
		t.Fatal("want error: shell stage without requires")
	}
}

func TestValidateUnknownNeeds(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[project.targets]]
id = "t"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
[base.debian]
linux-amd64 = "a"
[variants.debian]
base = "debian"
[[stages]]
name = "s"
needs = ["ghost"]
kind = "shell"
[stages.shell]
run = ["true"]
requires = ["a"]
`)
	errsOut := f.Validate()
	if len(errsOut) == 0 {
		t.Fatal("want error: unknown stage in needs")
	}
}

func TestParseWarnsUnknownTopLevelKey(t *testing.T) {
	_, warns, err := Parse([]byte(minimalConfig + "\n[ghost]\nx = 1\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(warns) != 1 || warns[0].Path != "ghost" {
		t.Fatalf("warns = %v, want one for ghost", warns)
	}
}

func TestParseKnownKeysCoverEveryField(t *testing.T) {
	// knownKeys 从 struct tag 推导：每个顶层字段都必须被覆盖，否则合法键会被误报。
	if len(knownKeys) != 8 {
		t.Fatalf("knownKeys = %v, want the 8 top-level keys", knownKeys)
	}
}
