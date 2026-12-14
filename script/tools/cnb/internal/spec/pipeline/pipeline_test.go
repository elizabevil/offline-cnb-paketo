package pipeline

import (
	"strings"
	"testing"
)

func parse(t *testing.T, data string) *Config {
	t.Helper()
	f, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

// head 是最小合法配置里 stages 之前的部分。
const head = `
apiVersion = "cnb/v2"
kind = "Pipeline"

[metadata]
name = "demo"

[[images.targets]]
id = "amd64-debian-gnu"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"

[[images.upstreams]]
id = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "debian:trixie-slim"

[[images.variants]]
id = "debian"
base = "upstreams.debian"
`

const minimalConfig = head + `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
`

// configWith 用给定的追加段拼出配置。
func configWith(t *testing.T, extra string) *Config {
	t.Helper()
	return parse(t, head+extra)
}

// wantErr 断言 Validate 报出包含 substr 的错误。
func wantErr(t *testing.T, errsOut []error, substr string) {
	t.Helper()
	for _, e := range errsOut {
		if strings.Contains(e.Error(), substr) {
			return
		}
	}
	t.Errorf("want error containing %q, got %v", substr, errsOut)
}

func TestValidateMinimal(t *testing.T) {
	f := parse(t, minimalConfig)
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateRejectsV1(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v1"
kind = "Pipeline"
[metadata]
name = "demo"
`)
	wantErr(t, f.Validate(), "cnb/v1 is not supported")
}

func TestUpstreamPlatformKeys(t *testing.T) {
	f := parse(t, minimalConfig)
	u, ok := f.FindUpstream("debian")
	if !ok {
		t.Fatal("upstream debian not found")
	}
	if u.MultiArch {
		t.Error("MultiArch should be false")
	}
	if got := u.Platforms["linux-amd64"]; got != "debian:trixie-slim" {
		t.Errorf("platform value = %q", got)
	}
}

func TestUpstreamMultiArch(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[images.targets]]
id = "t"
platform = "linux-amd64"
variant = "distroless"
libc = "gnu"
[[images.upstreams]]
id = "distroless"
multi_arch = true
image = "gcr.io/distroless/base-debian13"
[[images.variants]]
id = "distroless"
base = "upstreams.distroless"
`)
	u, ok := f.FindUpstream("distroless")
	if !ok {
		t.Fatal("upstream not found")
	}
	if u.Image != "gcr.io/distroless/base-debian13" {
		t.Errorf("image = %q", u.Image)
	}
	if got := u.ImageFor("linux-arm64"); got != "gcr.io/distroless/base-debian13" {
		t.Errorf("ImageFor(multi_arch) = %q", got)
	}
}

func TestValidateDuplicateTargetID(t *testing.T) {
	f := parse(t, `
apiVersion = "cnb/v2"
kind = "Pipeline"
[metadata]
name = "demo"
[[images.targets]]
id = "same"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
[[images.targets]]
id = "same"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"
`)
	wantErr(t, f.Validate(), "duplicate target id")
}

func TestValidateNeedsCycle(t *testing.T) {
	f := configWith(t, `
[[stages.shell]]
name = "a"
needs = ["b"]
run = ["true"]
requires = ["a"]

[[stages.shell]]
name = "b"
needs = ["a"]
run = ["true"]
requires = ["a"]
`)
	wantErr(t, f.Validate(), "dependency cycle")
}

func TestValidateShellRequiresFiles(t *testing.T) {
	f := configWith(t, `
[[stages.shell]]
name = "s"
run = ["true"]
`)
	wantErr(t, f.Validate(), "shell stages must list the files they need")
}

func TestValidateUnknownNeeds(t *testing.T) {
	f := configWith(t, `
[[stages.shell]]
name = "s"
needs = ["ghost"]
run = ["true"]
requires = ["a"]
`)
	wantErr(t, f.Validate(), `node "ghost" not found`)
}

func TestValidateKindFields(t *testing.T) {
	// 每个 kind 的必填字段都由各自类型校验，路径也带 kind。
	wantErr(t, configWith(t, `
[[stages.cnb]]
name = "c"
`).Validate(), "stages.cnb[0].command")
	wantErr(t, configWith(t, `
[[stages.cnb]]
name = "c"
command = "cnb"
`).Validate(), "stages.cnb[0].args")
	wantErr(t, configWith(t, `
[[stages.cnb]]
name = "c"
command = "cnb"
args = ["genrate"]
`).Validate(), "stages.cnb[0].args[0]")
	wantErr(t, configWith(t, `
[[stages.script]]
name = "s"
`).Validate(), "stages.script[0].command")
	wantErr(t, configWith(t, `
[[stages.shell]]
name = "sh"
requires = ["a"]
`).Validate(), "stages.shell[0].run")
}

func TestValidateDuplicateStageNameAcrossKinds(t *testing.T) {
	// 名字在三个数组之间也必须唯一。
	f := configWith(t, `
[[stages.shell]]
name = "same"
run = ["true"]
requires = ["a"]

[[stages.cnb]]
name = "same"
command = "cnb"
args = ["generate"]
`)
	wantErr(t, f.Validate(), "duplicate node name")
}

func TestTypedStages(t *testing.T) {
	f := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "cnb"
args = ["generate", "buildpack-order"]

[[stages.script]]
name = "load"
command = "docker/runtime/load.sh"
args = ["pind"]

[[stages.shell]]
name = "check"
run = ["true"]
requires = ["pipeline.toml"]
`)
	all := f.Stages.All()
	if len(all) != 3 {
		t.Fatalf("All() = %d stages, want 3", len(all))
	}
	cnb, ok := all[0].(CNBStage)
	if !ok {
		t.Fatalf("all[0] = %T, want CNBStage", all[0])
	}
	if cnb.Command != "cnb" || cnb.PerTarget == nil || *cnb.PerTarget {
		t.Errorf("cnb stage = %+v", cnb)
	}
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestParseRejectsUnknownKeys(t *testing.T) {
	// 顶层未知键
	if _, err := Parse([]byte(minimalConfig + "\n[ghost]\nx = 1\n")); err == nil {
		t.Fatal("want error for unknown top-level table")
	} else if !strings.Contains(err.Error(), "ghost") || !strings.Contains(err.Error(), "line") {
		t.Errorf("err = %v, want key path and line", err)
	}
	// 嵌套未知键（产出条目内拼错字段名）
	bad := strings.Replace(minimalConfig, "dockerfile =", "dockerfilex =", 1)
	if _, err := Parse([]byte(bad)); err == nil {
		t.Fatal("want error for unknown nested field")
	} else if !strings.Contains(err.Error(), "dockerfilex") {
		t.Errorf("err = %v, want nested key path", err)
	}
}

func TestValidateGlobalStagePlaceholders(t *testing.T) {
	// 全局阶段只跑一次：target 维度的占位符没有确定值，必须报错。
	bad := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "cnb"
args = ["generate", "--arch", "${target.arch}"]
`)
	wantErr(t, bad.Validate(), "must not use target-scoped placeholders")

	// 与 target 无关的占位符、以及 per-target 阶段用 target 占位符都合法。
	good := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "cnb"
args = ["generate", "--bundle", "${runtime.bundle}", "--registry", "${image.output_registry}"]

[[stages.cnb]]
name = "per-target"
command = "cnb"
args = ["generate", "--arch", "${target.arch}"]
`)
	if errsOut := good.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateMaterialsMustBeReferenced(t *testing.T) {
	// 声明了物料却没有任何 ${asset.<id>.*} 引用 = 死配置。
	unused := configWith(t, `
[materials.use]
linux-amd64 = ["distroless-static"]
`)
	wantErr(t, unused.Validate(), "materials.use.linux-amd64[0]")

	// 引用到了就合法。
	used := configWith(t, `
[materials.use]
linux-amd64 = ["uv"]

[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"
build_args = { UV_VERSION = "${asset.uv.version}" }
`)
	if errsOut := used.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateMaterialPlatformMustBeTarget(t *testing.T) {
	// 平台 key 必须是某个 target 用到的平台，否则这组声明永远不生效。
	f := configWith(t, `
[materials.use]
linux-arm64 = ["uv"]
`)
	wantErr(t, f.Validate(), "no target uses this platform")
}

func TestValidateOutputFields(t *testing.T) {
	// 说明必填：契约条目必须自解释。
	wantErr(t, configWith(t, `
[[images.outputs]]
id = "base"
command = "cnb"
dockerfile = "base.dockerfile"
`).Validate(), "images.outputs[0].description")

	// 可执行文件必填：省略就等于把"实际执行什么"藏起来。
	wantErr(t, configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
dockerfile = "base.dockerfile"
`).Validate(), "images.outputs[0].command")

	// Dockerfile 必填。
	wantErr(t, configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
`).Validate(), "images.outputs[0].dockerfile")

	// outdir 与 artifact 必须成对。
	wantErr(t, configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"
artifact = "base.tar"
`).Validate(), "images.outputs[0].outdir")
	wantErr(t, configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"
outdir = "/tmp/out"
`).Validate(), "images.outputs[0].artifact")

	// artifact 是文件名，不是路径（目录由 outdir 决定）。
	wantErr(t, configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"
outdir = "/tmp/out"
artifact = "images/base.tar"
`).Validate(), "expect a file name, not a path")
}

func TestValidateInputFields(t *testing.T) {
	// 读入条目必须有说明与来源路径。
	wantErr(t, configWith(t, `
[[images.inputs]]
id = "runtime-pind"
from = "/tmp/runtime-pind.tar"
`).Validate(), "images.inputs[0].description")
	wantErr(t, configWith(t, `
[[images.inputs]]
id = "runtime-pind"
description = "上游产出的 pind 归档"
`).Validate(), "images.inputs[0].from")

	// 同一 id 不得既是产出又是读入。
	dup := configWith(t, `
[[images.outputs]]
id = "runtime-pind"
description = "本项目产出的 pind"
command = "cnb"
dockerfile = "base.dockerfile"

[[images.inputs]]
id = "runtime-pind"
description = "上游产出的 pind 归档"
from = "/tmp/runtime-pind.tar"
`)
	wantErr(t, dup.Validate(), "is also used by")
}

func TestValidateOverrideMatch(t *testing.T) {
	// 维度键必须是 target 的维度。
	bad := configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"

[[images.outputs.overrides]]
match = { arch = "arm64" }
build_args = { X = "1" }
`)
	wantErr(t, bad.Validate(), "unknown match key")

	// 取值必须存在。
	ghost := configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"

[[images.outputs.overrides]]
match = { variant = "ghost" }
build_args = { X = "1" }
`)
	wantErr(t, ghost.Validate(), `variant "ghost" not found`)

	// 合法覆盖。
	ok := configWith(t, `
[[images.outputs]]
id = "base"
description = "基础镜像"
command = "cnb"
dockerfile = "base.dockerfile"

[[images.outputs.overrides]]
match = { variant = "debian" }
build_args = { X = "1" }
`)
	if errsOut := ok.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateGraphNamespace(t *testing.T) {
	// 镜像 id 与步骤名共用命名空间，重名会让 needs 指错。
	dup := configWith(t, `
[[images.outputs]]
id = "same"
description = "镜像"
command = "cnb"
dockerfile = "base.dockerfile"

[[stages.shell]]
name = "same"
run = ["true"]
requires = ["a"]
`)
	wantErr(t, dup.Validate(), "duplicate node name")
}

func TestValidateUpstreamCoversTargetPlatforms(t *testing.T) {
	// target 用了 arm64，但非 multi_arch 的上游只声明了 amd64
	missing := head + `
[[images.targets]]
id = "arm64-debian-gnu"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"
`
	wantErr(t, parse(t, missing).Validate(), "missing platform for target arm64-debian-gnu")
}

func TestValidateUpstreamRef(t *testing.T) {
	// 引用必须带 upstreams. 前缀，避免与变体/镜像名混淆。
	bad := strings.Replace(head, `base = "upstreams.debian"`, `base = "debian"`, 1)
	wantErr(t, parse(t, bad).Validate(), "expect upstreams.<id>")

	// 前缀对但 id 不存在。
	ghost := strings.Replace(head, `base = "upstreams.debian"`, `base = "upstreams.ghost"`, 1)
	wantErr(t, parse(t, ghost).Validate(), `"ghost" not found`)

	// 变体声明了却没有任何 target 使用 = 死变体。
	dead := strings.Replace(head, `[[images.variants]]
id = "debian"
base = "upstreams.debian"`, `[[images.variants]]
id = "debian"
base = "upstreams.debian"

[[images.variants]]
id = "musl"
base = "upstreams.debian"`, 1)
	wantErr(t, parse(t, dead).Validate(), "declared but not used by any target")
}

func TestValidateUndeclaredVariantStillReported(t *testing.T) {
	bad := head + `
[[images.targets]]
id = "ghost"
platform = "linux-amd64"
variant = "ghost"
libc = "gnu"
`
	wantErr(t, parse(t, bad).Validate(), `variant "ghost" not found`)
}

func TestValidateTargetPlatform(t *testing.T) {
	// 平台只接受协议里的 <os>-<arch> 且必须是 linux：不同写法（linux/amd64、
	// 裸架构、非 linux）都在 Validate 阶段拒绝，不会流到 podman。
	cases := []string{"linux/amd64", "amd64", "linux-x86_64", "darwin-arm64", "linux-riscv64"}
	for _, platform := range cases {
		cfg := strings.Replace(head, `platform = "linux-amd64"`, `platform = "`+platform+`"`, 1)
		f := parse(t, cfg)
		if errsOut := f.Validate(); len(errsOut) == 0 {
			t.Errorf("platform %q should be rejected", platform)
		}
	}
}

func TestValidateTargetRegistryAndTag(t *testing.T) {
	bad := configWith(t, `
[[images.targets]]
id = "other"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
output_registry = "https://registry.example.com"
`)
	wantErr(t, bad.Validate(), "no scheme")

	badTag := configWith(t, `
[[images.targets]]
id = "other"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"
tag = "bad:tag"
`)
	wantErr(t, badTag.Validate(), "images.targets[1].tag")
}

func TestTargetPlatformDerivations(t *testing.T) {
	tgt := Target{ID: "x", Platform: "linux-arm64", Variant: "debian", Libc: "gnu"}
	if got := tgt.Arch(); got != "arm64" {
		t.Errorf("Arch() = %q", got)
	}
	if got := tgt.ContainerPlatform(); got != "linux/arm64" {
		t.Errorf("ContainerPlatform() = %q", got)
	}
	if got := tgt.Registry("localhost"); got != "localhost" {
		t.Errorf("Registry() = %q", got)
	}
	tgt.OutputRegistry = "other.example.com"
	if got := tgt.Registry("localhost"); got != "other.example.com" {
		t.Errorf("Registry() = %q, want local override", got)
	}
}

func TestSetDefaultsOutputRegistry(t *testing.T) {
	// 没有声明 output_registry：SetDefaults 补 localhost。
	f := configWith(t, `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`)
	if f.Images.OutputRegistry != "" {
		t.Fatalf("precondition: registry = %q, want empty", f.Images.OutputRegistry)
	}
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
	if f.Images.OutputRegistry != "" {
		t.Errorf("Validate 不应改写配置: registry = %q", f.Images.OutputRegistry)
	}
	f.SetDefaults()
	if f.Images.OutputRegistry != DefaultRegistry {
		t.Errorf("registry = %q, want %q", f.Images.OutputRegistry, DefaultRegistry)
	}

	// 显式声明时不覆盖（幂等）
	explicit := configWith(t, `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`)
	explicit.Images.OutputRegistry = "registry.example.com"
	explicit.SetDefaults()
	if explicit.Images.OutputRegistry != "registry.example.com" {
		t.Errorf("registry = %q, want explicit value", explicit.Images.OutputRegistry)
	}
}
