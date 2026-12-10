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
[[images.contracts]]
id = "base"

[[stages.image]]
name = "base"
image    = "base"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
`

// configWith 用给定的 stages 段替换最小配置的 stages 段。
func configWith(t *testing.T, stages string) *Config {
	t.Helper()
	return parse(t, head+stages)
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
	wantErr(t, f.Validate(), `stage "ghost" not found`)
}

func TestValidateKindFields(t *testing.T) {
	// 每个 kind 的必填字段都由各自类型校验，路径也带 kind。
	wantErr(t, configWith(t, `
[[stages.image]]
name = "img"
`).Validate(), "stages.image[0].image")
	wantErr(t, configWith(t, `
[[stages.image]]
name = "img"
image    = "base"
`).Validate(), "stages.image[0].dockerfile")
	wantErr(t, configWith(t, `
[[stages.cnb]]
name = "c"
`).Validate(), "stages.cnb[0].command")
	wantErr(t, configWith(t, `
[[stages.script]]
name = "s"
`).Validate(), "stages.script[0].script")
	wantErr(t, configWith(t, `
[[stages.shell]]
name = "sh"
requires = ["a"]
`).Validate(), "stages.shell[0].run")
}

func TestValidateDuplicateStageNameAcrossKinds(t *testing.T) {
	// 名字在四个数组之间也必须唯一。
	f := configWith(t, `
[[stages.shell]]
name = "same"
run = ["true"]
requires = ["a"]

[[stages.cnb]]
name = "same"
command = "generate"
`)
	wantErr(t, f.Validate(), "duplicate stage name")
}

func TestTypedStages(t *testing.T) {
	f := configWith(t, `
[[images.contracts]]
id = "base"

[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["buildpack-order"]

[[stages.image]]
name = "base"
needs = ["order"]
image    = "base"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
context = "."

[stages.image.variants.debian]
build_args = { PREP_IMAGE = "${variant.prep}" }

[[stages.script]]
name = "load"
script = "docker/runtime/load.sh"
args = ["pind"]

[[stages.shell]]
name = "check"
run = ["true"]
requires = ["pipeline.toml"]
`)
	all := f.Stages.All()
	if len(all) != 4 {
		t.Fatalf("All() = %d stages, want 4", len(all))
	}
	if got := all[0].Kind(); got != KindImage {
		t.Errorf("first kind = %s, want image", got)
	}

	img, ok := all[0].(ImageStage)
	if !ok {
		t.Fatalf("all[0] = %T, want ImageStage", all[0])
	}
	if img.Dockerfile == "" || img.Image != "base" {
		t.Errorf("image stage = %+v", img)
	}
	if got := img.Variants["debian"].BuildArgs["PREP_IMAGE"]; got != "${variant.prep}" {
		t.Errorf("variant build arg = %q", got)
	}

	cnb, ok := all[2].(CNBStage)
	if !ok {
		t.Fatalf("all[2] = %T, want CNBStage", all[2])
	}
	if cnb.Command != "generate" || cnb.PerTarget == nil || *cnb.PerTarget {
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
	// 嵌套未知键（stage 内拼错字段名）
	bad := strings.Replace(minimalConfig, "dockerfile =", "dockerfilex =", 1)
	if _, err := Parse([]byte(bad)); err == nil {
		t.Fatal("want error for unknown nested field")
	} else if !strings.Contains(err.Error(), "stages.image.dockerfilex") {
		t.Errorf("err = %v, want nested key path", err)
	}
}

func TestValidateImageVariantOverrides(t *testing.T) {
	// 键必须是某个 [[images.targets]] 用到的变体，否则 build_args 永不生效。
	f := configWith(t, `
[[images.contracts]]
id = "base"

[[stages.image]]
name       = "base"
image      = "base"
dockerfile = "base.dockerfile"

[stages.image.variants.ghost]
build_args = { X = "${variant.base}" }
`)
	wantErr(t, f.Validate(), `stages.image[0].variants.ghost`)

	ok := configWith(t, `
[[images.contracts]]
id = "base"

[[stages.image]]
name       = "base"
image      = "base"
dockerfile = "base.dockerfile"

[stages.image.variants.debian]
build_args = { X = "${variant.base}" }
`)
	if errsOut := ok.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateGlobalStagePlaceholders(t *testing.T) {
	// 全局阶段只跑一次：target 维度的占位符没有确定值，必须报错。
	bad := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["--arch", "${target.arch}"]
`)
	wantErr(t, bad.Validate(), "must not use target-scoped placeholders")

	// 物料里按平台取值的那两个占位符同样属于 target 维度。
	badAsset := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["--path", "${asset.uv.path}"]
`)
	wantErr(t, badAsset.Validate(), "must not use target-scoped placeholders")

	// 上游镜像同样按平台解析。
	badUpstream := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["--base", "${upstreams.debian}"]
`)
	wantErr(t, badUpstream.Validate(), "must not use target-scoped placeholders")

	// 与 target 无关的占位符、以及 per-target 阶段用 target 占位符都合法。
	good := configWith(t, `
[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["--repo", "${runtime.repo}", "--registry", "${image.registry}", "--version", "${asset.uv.version}"]

[[stages.cnb]]
name = "per-target"
command = "generate"
args = ["--arch", "${target.arch}"]
`)
	if errsOut := good.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateMaterialsMustBeReferenced(t *testing.T) {
	// 声明了物料却没有任何 ${asset.<id>.*} 引用 = 死配置。
	unused := strings.Replace(head, `[[images.variants]]
id = "debian"
base = "upstreams.debian"`, `[[images.variants]]
id = "debian"
base = "upstreams.debian"

[materials.use]
linux-amd64 = ["distroless-static"]`, 1) + `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, unused).Validate(), "materials.use.linux-amd64[0]")

	// 引用到了就合法。
	usedConfig := strings.Replace(head, `[[images.variants]]
id = "debian"
base = "upstreams.debian"`, `[[images.variants]]
id = "debian"
base = "upstreams.debian"

[materials.use]
linux-amd64 = ["uv"]`, 1) + `
[[images.contracts]]
id = "base"

[[stages.image]]
name = "base"
image    = "base"
dockerfile = "base.dockerfile"
build_args = { UV_VERSION = "${asset.uv.version}" }
`
	if errsOut := parse(t, usedConfig).Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateMaterialPlatformMustBeTarget(t *testing.T) {
	// 平台 key 必须是某个 target 用到的平台，否则这组声明永远不生效。
	cfg := strings.Replace(head, `[[images.variants]]
id = "debian"
base = "upstreams.debian"`, `[[images.variants]]
id = "debian"
base = "upstreams.debian"

[materials.use]
linux-arm64 = ["uv"]`, 1) + `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, cfg).Validate(), "no target uses this platform")
}

func TestValidateCNBStageCommand(t *testing.T) {
	// 拼错的子命令必须在 Validate 阶段失败，而不是运行时 unknown command。
	bad := configWith(t, `
[[stages.cnb]]
name = "order"
command = "genrate"
`)
	wantErr(t, bad.Validate(), "stages.cnb[0].command")

	// 递归入口不在白名单里。
	recursive := configWith(t, `
[[stages.cnb]]
name = "loop"
command = "pipeline"
`)
	wantErr(t, recursive.Validate(), "stages.cnb[0].command")

	// 白名单内的命令合法。
	good := configWith(t, `
[[stages.cnb]]
name = "order"
command = "generate"
`)
	if errsOut := good.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestGlobalStageAllowsEscapedPlaceholders(t *testing.T) {
	// $${target.arch} 是字面量，不是 target 维度引用，全局阶段里合法。
	f := configWith(t, `
[[stages.shell]]
name = "s"
per_target = false
run = ["sh", "-c", "echo $${target.arch}"]
requires = ["pipeline.toml"]
`)
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateImageContracts(t *testing.T) {
	// image 指向不存在的契约条目
	ghost := configWith(t, `
[[stages.image]]
name       = "base"
image      = "ghost"
dockerfile = "base.dockerfile"
`)
	wantErr(t, ghost.Validate(), `stages.image[0].image`)

	// 孤儿契约：既没有 image 阶段构建它，也没声明 artifact
	orphan := configWith(t, `
[[images.contracts]]
id = "orphan"

[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`)
	wantErr(t, orphan.Validate(), "dead contract")

	// 消费方契约（有 artifact、没有 image 阶段）合法
	consume := configWith(t, `
[[images.contracts]]
id = "upstream"
artifact = "upstream-${target.variant}.tar"

[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`)
	if errsOut := consume.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateArtifacts(t *testing.T) {
	// 两个产出契约用同一个归档名 → Validate 直接报（plan 会生成两个 save 阶段
	// 写同一个文件，后者覆盖前者）。
	dup := configWith(t, `
[[images.contracts]]
id = "a"
artifact = "same.tar"

[[images.contracts]]
id = "b"
artifact = "same.tar"

[[stages.image]]
name = "a"
image = "a"
dockerfile = "a.dockerfile"

[[stages.image]]
name = "b"
image = "b"
dockerfile = "a.dockerfile"
`)
	wantErr(t, dup.Validate(), "duplicate artifact name")

	// 含变体占位符的名字在不同变体下不冲突
	perVariant := configWith(t, `
[[images.contracts]]
id = "a"
artifact = "a-${target.variant}.tar"

[[images.contracts]]
id = "b"
artifact = "b-${target.variant}.tar"

[[stages.image]]
name = "a"
image = "a"
dockerfile = "a.dockerfile"

[[stages.image]]
name = "b"
image = "b"
dockerfile = "a.dockerfile"
`)
	if errsOut := perVariant.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}

	// 只允许 ${target.variant}
	badRef := configWith(t, `
[[images.contracts]]
id = "a"
artifact = "a-${variant.base}.tar"

[[stages.image]]
name = "a"
image = "a"
dockerfile = "a.dockerfile"
`)
	wantErr(t, badRef.Validate(), "artifact names may only use ${target.variant}")
}

func TestValidateUpstreamCoversTargetPlatforms(t *testing.T) {
	// target 用了 arm64，但非 multi_arch 的上游只声明了 amd64
	missing := head + `
[[images.targets]]
id = "arm64-debian-gnu"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"

[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, missing).Validate(), "missing platform for target arm64-debian-gnu")

	// multi_arch 的上游不需要逐平台声明
	multi := strings.Replace(head, `[[images.upstreams]]
id = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "debian:trixie-slim"`, `[[images.upstreams]]
id = "debian"
multi_arch = true
image = "gcr.io/distroless/base-debian13"`, 1)
	multi += `
[[images.targets]]
id = "arm64-debian-gnu"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"

[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	if errsOut := parse(t, multi).Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
}

func TestValidateUpstreamRef(t *testing.T) {
	// 引用必须带 upstreams. 前缀，避免与变体/镜像名混淆。
	bad := strings.Replace(head, `base = "upstreams.debian"`, `base = "debian"`, 1) + `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, bad).Validate(), "expect upstreams.<id>")

	// 前缀对但 id 不存在。
	ghost := strings.Replace(head, `base = "upstreams.debian"`, `base = "upstreams.ghost"`, 1) + `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, ghost).Validate(), `"ghost" not found`)

	// 变体声明了却没有任何 target 使用 = 死变体。
	dead := strings.Replace(head, `[[images.variants]]
id = "debian"
base = "upstreams.debian"`, `[[images.variants]]
id = "debian"
base = "upstreams.debian"

[[images.variants]]
id = "musl"
base = "upstreams.debian"`, 1) + `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, dead).Validate(), "declared but not used by any target")
}

func TestValidateUndeclaredVariantStillReported(t *testing.T) {
	// 覆盖检查不能顺手吞掉「target 引用了未声明的变体」这条错误。
	bad := head + `
[[images.targets]]
id = "ghost"
platform = "linux-amd64"
variant = "ghost"
libc = "gnu"

[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
	wantErr(t, parse(t, bad).Validate(), `variant "ghost" not found`)
}

func TestValidateTargetPlatform(t *testing.T) {
	// 平台只接受协议里的 <os>-<arch> 且必须是 linux：不同写法（linux/amd64、
	// 裸架构、非 linux）都在 Validate 阶段拒绝，不会流到 podman。
	cases := []string{"linux/amd64", "amd64", "linux-x86_64", "darwin-arm64", "linux-riscv64"}
	for _, platform := range cases {
		cfg := head + `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`
		cfg = strings.Replace(cfg, `platform = "linux-amd64"`, `platform = "`+platform+`"`, 1)
		f := parse(t, cfg)
		errsOut := f.Validate()
		if len(errsOut) == 0 {
			t.Errorf("platform %q should be rejected", platform)
		}
	}
}

func TestTargetPlatformDerivations(t *testing.T) {
	tgt := Target{ID: "x", Platform: "linux-arm64", Variant: "debian", Libc: "gnu"}
	if got := tgt.Arch(); got != "arm64" {
		t.Errorf("Arch() = %q", got)
	}
	if got := tgt.ContainerPlatform(); got != "linux/arm64" {
		t.Errorf("ContainerPlatform() = %q", got)
	}
}

func TestValidateDefaultsRegistry(t *testing.T) {
	// head 没有声明 registry：Validate 补 localhost，plan/variables 读到的就是它。
	f := configWith(t, `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`)
	if f.Images.Registry != "" {
		t.Fatalf("precondition: registry = %q, want empty", f.Images.Registry)
	}
	if errsOut := f.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
	if f.Images.Registry != DefaultRegistry {
		t.Errorf("registry = %q, want %q", f.Images.Registry, DefaultRegistry)
	}

	// 显式声明时不覆盖
	explicit := configWith(t, `
[[stages.shell]]
name = "s"
run = ["true"]
requires = ["pipeline.toml"]
`)
	explicit.Images.Registry = "registry.example.com"
	if errsOut := explicit.Validate(); len(errsOut) > 0 {
		t.Fatalf("Validate: %v", errsOut)
	}
	if explicit.Images.Registry != "registry.example.com" {
		t.Errorf("registry = %q, want explicit value", explicit.Images.Registry)
	}
}
