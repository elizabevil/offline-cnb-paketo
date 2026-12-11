package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
	specpipeline "learn-cnb-paketo/tools/cnb/internal/spec/pipeline"
)

const demoConfig = `
apiVersion = "cnb/v2"
kind = "Pipeline"

[metadata]
name = "demo"

[images]
output_registry = "localhost"

[[images.targets]]
id = "amd64-debian-gnu"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"

[[images.targets]]
id = "arm64-debian-gnu"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"

[[images.upstreams]]
id = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "debian:amd64"
linux-arm64 = "debian:arm64"

[[images.variants]]
id = "debian"
base = "upstreams.debian"

[materials]
manifest = "assets.toml"

[materials.use]
linux-amd64 = ["uv"]
linux-arm64 = ["uv"]

[[images.outputs]]
id = "base"
description = "基础镜像"
command = "/opt/cnb/cnb"
needs = ["order"]
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
context = "."
build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}" }

[[images.outputs]]
id = "runtime-pind"
description = "runtime sidecar（pind）"
command = "/opt/cnb/cnb"
needs = ["base"]
dockerfile = "docker/variants/${target.variant}/runtime-pind.dockerfile"
outdir = "../../bundle/${target.platform}/images"
artifact = "runtime-pind-${target.variant}.tar"

[[stages.cnb]]
name = "order"
per_target = false
command = "/opt/cnb/cnb"
args = ["generate", "buildpack-order"]
`

func testManifest(t *testing.T) *manifest.Manifest {
	t.Helper()
	return &manifest.Manifest{
		Assets: []manifest.Asset{{
			ID:      "uv",
			Version: "0.13.10",
			Unpack:  manifest.Unpack{Kind: manifest.KindBin, Dir: "uv/${version}"},
		}},
	}
}

func buildDemo(t *testing.T, opts Options) *Plan {
	t.Helper()
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p, err := Build(f, testManifest(t), opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return p
}

// testOptions builds a fake project tree. The image stages read their
// Dockerfiles during validation, so the ARG surface must exist on disk.
func testOptions(t *testing.T) Options {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"docker/variants/debian/base.dockerfile":         "FROM debian\nARG BASE_IMAGE\nARG UV_VERSION\n",
		"docker/variants/debian/runtime-pind.dockerfile": "FROM scratch\n",
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Options{ConfigDir: dir, Materials: "/repo/project", Repo: "/repo", Bundle: "/repo/bundle"}
}

func TestBuildExpandsAllTargets(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	if len(p.Targets) != 2 {
		t.Fatalf("targets = %v", p.Targets)
	}
	// 1 global + 2 targets x (2 image stages + 1 archive stage)
	if len(p.Stages) != 7 {
		t.Fatalf("stages = %d, want 7", len(p.Stages))
	}
}

func TestStageNamesAreTargetScoped(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	seen := map[string]bool{}
	for _, st := range p.Stages {
		if seen[st.Name] {
			t.Fatalf("duplicate stage name %q", st.Name)
		}
		seen[st.Name] = true
	}
	if !seen["base@amd64-debian-gnu"] {
		t.Errorf("missing target-scoped stage name, got %v", seen)
	}
}

func TestGlobalStageRunsOnce(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	count := 0
	for _, st := range p.Stages {
		if st.Name == "order" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("global stage count = %d, want 1", count)
	}
}

func TestBuildArgsResolvedPerTarget(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	got := map[string]string{}
	for _, st := range p.Stages {
		if st.Target == "" {
			continue
		}
		for i := 0; i+1 < len(st.Argv); i++ {
			if st.Argv[i] == "--build-arg" {
				k, v, ok := strings.Cut(st.Argv[i+1], "=")
				if ok {
					got[st.Target+"/"+k] = v
				}
			}
		}
	}
	if got["amd64-debian-gnu/BASE_IMAGE"] != "debian:amd64" {
		t.Errorf("amd64 BASE_IMAGE = %q", got["amd64-debian-gnu/BASE_IMAGE"])
	}
	if got["arm64-debian-gnu/BASE_IMAGE"] != "debian:arm64" {
		t.Errorf("arm64 BASE_IMAGE = %q", got["arm64-debian-gnu/BASE_IMAGE"])
	}
	if got["amd64-debian-gnu/UV_VERSION"] != "0.13.10" {
		t.Errorf("UV_VERSION = %q", got["amd64-debian-gnu/UV_VERSION"])
	}
}

func TestDockerfilePathExpanded(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	for _, st := range p.Stages {
		for _, a := range st.Argv {
			if strings.Contains(a, "${") {
				t.Errorf("unexpanded placeholder in argv: %q", a)
			}
		}
	}
}

func TestSelectSingleTarget(t *testing.T) {
	opts := testOptions(t)
	opts.Target = "arm64-debian-gnu"
	p := buildDemo(t, opts)
	if len(p.Targets) != 1 || p.Targets[0] != "arm64-debian-gnu" {
		t.Fatalf("targets = %v", p.Targets)
	}
}

func TestUnknownTargetFails(t *testing.T) {
	opts := testOptions(t)
	opts.Target = "ghost"
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(f, testManifest(t), opts); err == nil {
		t.Fatal("want error for unknown target")
	}
}

func TestOutputReferenceRule(t *testing.T) {
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatal(err)
	}
	lock := testManifest(t)
	vars, err := newVars(f, lock, testOptions(t), f.Images.Targets[0])
	if err != nil {
		t.Fatal(err)
	}
	got, err := vars.expand("${output.base}")
	if err != nil {
		t.Fatal(err)
	}
	want := "localhost/demo/base:amd64-debian-gnu"
	if got != want {
		t.Errorf("output.base = %q, want %q", got, want)
	}
}

func TestArtifactPathRule(t *testing.T) {
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatal(err)
	}
	opts := testOptions(t)
	vars, err := newVars(f, testManifest(t), opts, f.Images.Targets[0])
	if err != nil {
		t.Fatal(err)
	}
	got, err := vars.expand("${artifact.runtime-pind}")
	if err != nil {
		t.Fatal(err)
	}
	// 归档路径相对配置目录（../../bundle/…），协议展开成绝对路径。
	want := filepath.Join(opts.ConfigDir, "../../bundle/linux-amd64/images/runtime-pind-debian.tar")
	if got != want {
		t.Errorf("artifact = %q, want %q", got, want)
	}
}

func TestUnknownPlaceholderFails(t *testing.T) {
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatal(err)
	}
	vars, err := newVars(f, testManifest(t), testOptions(t), f.Images.Targets[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vars.expand("${ghost}"); err == nil {
		t.Fatal("want error for unknown placeholder")
	}
}

func buildFrom(t *testing.T, config string, opts Options) error {
	t.Helper()
	f, err := specpipeline.Parse([]byte(config))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, err = Build(f, testManifest(t), opts)
	return err
}

func TestLiteralBuildArgRejected(t *testing.T) {
	config := strings.Replace(demoConfig,
		`build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}" }`,
		`build_args = { BASE_IMAGE = "debian:amd64", UV_VERSION = "${asset.uv.version}" }`, 1)
	err := buildFrom(t, config, testOptions(t))
	if err == nil || !strings.Contains(err.Error(), "is a literal") {
		t.Fatalf("err = %v, want literal rejection", err)
	}
}

func TestUndeclaredBuildArgRejected(t *testing.T) {
	config := strings.Replace(demoConfig,
		`build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}" }`,
		`build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}", GHOST = "${target.arch}" }`, 1)
	err := buildFrom(t, config, testOptions(t))
	if err == nil || !strings.Contains(err.Error(), "declares no ARG") {
		t.Fatalf("err = %v, want undeclared ARG rejection", err)
	}
}

func TestMissingArgWithoutDefaultRejected(t *testing.T) {
	opts := testOptions(t)
	// The Dockerfile requires BASE_IMAGE and UV_VERSION, but this stage passes
	// neither, so both are fatal at plan time.
	config := strings.Replace(demoConfig,
		`build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}" }`, ``, 1)
	// 去掉这组参数后 uv 物料也没人引用了，一并删掉，避免先撞上「声明即引用」校验。
	config = strings.Replace(config, "[materials.use]\nlinux-amd64 = [\"uv\"]\nlinux-arm64 = [\"uv\"]\n", "", 1)
	err := buildFrom(t, config, opts)
	if err == nil || !strings.Contains(err.Error(), "does not pass it") {
		t.Fatalf("err = %v, want missing ARG rejection", err)
	}
}

func TestDockerfileTargetsAreAbsolute(t *testing.T) {
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatal(err)
	}
	targets, err := DockerfileTargets(f, testManifest(t), testOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 4 {
		t.Fatalf("targets = %d, want 4 (2 targets x 2 image stages)", len(targets))
	}
	for _, tgt := range targets {
		if !filepath.IsAbs(tgt.Dockerfile) {
			t.Errorf("Dockerfile not absolute: %q", tgt.Dockerfile)
		}
		if !filepath.IsAbs(tgt.Context) {
			t.Errorf("Context not absolute: %q", tgt.Context)
		}
	}
}

func TestImageStagesAreTagged(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	got := map[string]string{}
	for _, st := range p.Stages {
		for i := 0; i+1 < len(st.Argv); i++ {
			if st.Argv[i] == "--tag" {
				got[st.Name] = st.Argv[i+1]
			}
		}
	}
	if got["base@amd64-debian-gnu"] != "localhost/demo/base:amd64-debian-gnu" {
		t.Errorf("base tag = %q", got["base@amd64-debian-gnu"])
	}
	if got["runtime-pind@arm64-debian-gnu"] != "localhost/demo/runtime-pind:arm64-debian-gnu" {
		t.Errorf("runtime-pind tag = %q", got["runtime-pind@arm64-debian-gnu"])
	}
}

func TestArchiveStageExportsArtifact(t *testing.T) {
	opts := testOptions(t)
	p := buildDemo(t, opts)
	var found bool
	for _, st := range p.Stages {
		if st.Name != "runtime-pind.save@amd64-debian-gnu" {
			continue
		}
		found = true
		joined := strings.Join(st.Argv, " ")
		want := filepath.Join(opts.ConfigDir, "../../bundle/linux-amd64/images/runtime-pind-debian.tar")
		if !strings.Contains(joined, "--archive "+want) {
			t.Errorf("argv = %v", st.Argv)
		}
		if !strings.Contains(joined, "--checksum") {
			t.Errorf("argv = %v", st.Argv)
		}
	}
	if !found {
		t.Fatal("missing archive stage")
	}
}

func TestBaseHasNoArchiveStage(t *testing.T) {
	p := buildDemo(t, testOptions(t))
	for _, st := range p.Stages {
		if strings.Contains(st.Name, "base.save") {
			t.Fatalf("base declares no artifact, got stage %q", st.Name)
		}
	}
}

func TestStagesUseDeclaredCommand(t *testing.T) {
	// 可执行文件由阶段显式声明：argv[0] 就是它。
	p := buildDemo(t, testOptions(t))
	want := "/opt/cnb/cnb"
	for _, st := range p.Stages {
		if len(st.Argv) == 0 || st.Argv[0] != want {
			t.Errorf("stage %q argv[0] = %q, want %q", st.Name, st.Argv[0], want)
		}
	}
}

func TestOverrideChangesCommand(t *testing.T) {
	// 覆盖条件命中时，可执行文件与配方一起被替换。
	config := strings.Replace(demoConfig, `build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}" }`,
		`build_args = { BASE_IMAGE = "${variant.base}", UV_VERSION = "${asset.uv.version}" }

[[images.outputs.overrides]]
match = { variant = "debian" }
command = "/opt/cnb/other-cnb"`, 1)
	f, err := specpipeline.Parse([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(f, testManifest(t), testOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, st := range p.Stages {
		if st.Name == "base@amd64-debian-gnu" && st.Argv[0] == "/opt/cnb/other-cnb" {
			found = true
		}
	}
	if !found {
		t.Errorf("覆盖后的可执行文件未生效: %+v", p.Stages)
	}
}

func TestPathsAreAbsoluteRegardlessOfWorkdir(t *testing.T) {
	// 配置里的路径锚定 pipeline 配置文件所在目录：workdir 只改进程 cwd，不能改锚点。
	config := strings.Replace(demoConfig,
		`[[stages.image]]
name = "runtime-pind"
needs = ["base"]
image    = "runtime-pind"`,
		`[[stages.image]]
name = "runtime-pind"
needs = ["base"]
image    = "runtime-pind"
workdir = "docker"`, 1)
	f, err := specpipeline.Parse([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	opts := testOptions(t)
	p, err := Build(f, testManifest(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range p.Stages {
		if !strings.HasPrefix(st.Name, "runtime-pind@") {
			continue
		}
		joined := strings.Join(st.Argv, " ")
		wantFile := filepath.Join(opts.ConfigDir, "docker/variants/debian/runtime-pind.dockerfile")
		if !strings.Contains(joined, "--file "+wantFile) {
			t.Errorf("argv = %v, want absolute --file %s", st.Argv, wantFile)
		}
		// 构建上下文目录用位置参数（与 podman/docker build 一致）。
		if st.Argv[len(st.Argv)-1] != opts.ConfigDir {
			t.Errorf("argv = %v, want absolute context dir %s", st.Argv, opts.ConfigDir)
		}
	}
}
func TestDuplicateExpandedStageNameRejected(t *testing.T) {
	// 镜像契约有 artifact 时会自动生成 <name>.save 阶段；用户再声明同名阶段
	// 会与它撞名，--until 只命中其中一条。
	config := strings.Replace(demoConfig,
		`[[images.outputs]]
id = "runtime-pind"`,
		`[[stages.shell]]
name = "runtime-pind.save"
run = ["true"]
requires = ["pipeline.toml"]

[[images.outputs]]
id = "runtime-pind"`, 1)
	err := buildFrom(t, config, testOptions(t))
	if err == nil || !strings.Contains(err.Error(), "duplicate expanded stage name") {
		t.Fatalf("err = %v, want duplicate-name rejection", err)
	}
}

func TestPlaceholderEscape(t *testing.T) {
	f, err := specpipeline.Parse([]byte(demoConfig))
	if err != nil {
		t.Fatal(err)
	}
	vars, err := newVars(f, testManifest(t), testOptions(t), f.Images.Targets[0])
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"$${target.arch}":   "${target.arch}", // 转义成字面量
		"$$":                "$",
		"$$$$":              "$$",
		"x-$${target.arch}": "x-${target.arch}",
		"${target.arch}":    "amd64",
	}
	for in, want := range cases {
		got, err := vars.expand(in)
		if err != nil {
			t.Errorf("expand(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("expand(%q) = %q, want %q", in, got, want)
		}
	}
	// 转义后剩下的字面量不再触发未知占位符错误。
	if _, err := vars.expand("sh -c 'echo $${HOME}'"); err != nil {
		t.Errorf("escaped shell variable should pass: %v", err)
	}
}

func TestEscapedPlaceholderInShellStage(t *testing.T) {
	// shell 阶段里写 shell 自己的变量：$${HOME} 输出 ${HOME}。
	config := strings.Replace(demoConfig,
		`[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["buildpack-order"]`,
		`[[stages.cnb]]
name = "order"
per_target = false
command = "generate"
args = ["buildpack-order"]

[[stages.shell]]
name = "echo-home"
run = ["sh", "-c", "echo $${HOME}/x"]
requires = ["pipeline.toml"]`, 1)
	f, err := specpipeline.Parse([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(f, testManifest(t), testOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range p.Stages {
		if !strings.HasPrefix(st.Name, "echo-home@") {
			continue
		}
		if got := st.Argv[len(st.Argv)-1]; got != "echo ${HOME}/x" {
			t.Errorf("shell argv = %q, want literal ${HOME}", got)
		}
	}
}

func TestValidatePaths(t *testing.T) {
	// 配置声明的路径（script/context/requires）只有在 ValidatePaths 打开时才 stat：
	// plan 本身要能在物料未落盘时离线可用。
	cases := []struct {
		name    string
		extra   string
		wantErr string
	}{
		{
			name: "missing script",
			extra: `
[[stages.script]]
name = "load"
command = "docker/runtime/load.sh"`,
			wantErr: "stages[load].script",
		},
		{
			name: "missing shell requires",
			extra: `
[[stages.shell]]
name = "smoke"
run = ["true"]
requires = ["tests/images/missing.sh"]`,
			wantErr: "stages[smoke].requires[0]",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, err := specpipeline.Parse([]byte(demoConfig + c.extra))
			if err != nil {
				t.Fatal(err)
			}
			opts := testOptions(t)
			if _, err := Build(f, testManifest(t), opts); err != nil {
				t.Fatalf("Build without ValidatePaths: %v", err)
			}
			opts.ValidatePaths = true
			_, err = Build(f, testManifest(t), opts)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("Build with ValidatePaths: err = %v, want %q", err, c.wantErr)
			}
		})
	}

	// context 目录不存在
	missingContext := strings.Replace(demoConfig, `context = "."`, `context = "does/not/exist"`, 1)
	f, err := specpipeline.Parse([]byte(missingContext))
	if err != nil {
		t.Fatal(err)
	}
	opts := testOptions(t)
	opts.ValidatePaths = true
	_, err = Build(f, testManifest(t), opts)
	if err == nil || !strings.Contains(err.Error(), "images.outputs.base.context") {
		t.Fatalf("Build with ValidatePaths: err = %v, want context error", err)
	}

	// 流水线自建的暂存目录（.build/…）不参与存在性校验
	staged := demoConfig + `
[[stages.shell]]
name = "staged"
run = ["true"]
requires = [".build/buildpacks"]`
	f, err = specpipeline.Parse([]byte(staged))
	if err != nil {
		t.Fatal(err)
	}
	opts = testOptions(t)
	opts.ValidatePaths = true
	// 暂存目录在配置目录下（配置里的路径锚配置目录），仓库根即配置目录。
	opts.Repo = opts.ConfigDir
	if _, err := Build(f, testManifest(t), opts); err != nil {
		t.Fatalf("Build: staged path should be skipped: %v", err)
	}
}

func TestValidatePathsHiddenRepoRoot(t *testing.T) {
	// 仓库本身位于隐藏目录（~/.work/repo）时不能被当成暂存区整棵跳过：
	// 暂存判定只看仓库根以下的路径分量。
	repo := filepath.Join(t.TempDir(), ".work")
	for name, body := range map[string]string{
		"docker/variants/debian/base.dockerfile":         "FROM debian\nARG BASE_IMAGE\nARG UV_VERSION\n",
		"docker/variants/debian/runtime-pind.dockerfile": "FROM scratch\n",
	} {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := specpipeline.Parse([]byte(demoConfig + `
[[stages.script]]
name = "load"
command = "docker/runtime/load.sh"`))
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		ConfigDir:     repo,
		Materials:     repo,
		Repo:          repo,
		Bundle:        filepath.Join(repo, "bundle"),
		ValidatePaths: true,
	}
	_, err = Build(f, testManifest(t), opts)
	if err == nil || !strings.Contains(err.Error(), "stages[load].script") {
		t.Fatalf("Build: err = %v, want missing script error", err)
	}
}

// TestInputRefsCollectedPerStage：只有真正引用了输入的阶段才登记它，
// 没引用的阶段不该被"上游产物缺失"阻塞。
func TestInputRefsCollectedPerStage(t *testing.T) {
	config := demoConfig + `
[[images.inputs]]
id = "upstream-pind"
description = "上游产出的 pind 归档"
from = "../../bundle/${target.platform}/images/runtime-pind-${target.variant}.tar"

[[stages.script]]
name = "load-pind"
command = "docker/runtime/load.sh"
args = ["pind", "${artifact.upstream-pind}"]
`
	f, err := specpipeline.Parse([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(f, testManifest(t), testOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	var loader *Stage
	for i, st := range p.Stages {
		if st.Name == "load-pind@amd64-debian-gnu" {
			loader = &p.Stages[i]
		}
	}
	if loader == nil {
		t.Fatal("load-pind stage not found")
	}
	path, ok := loader.InputPaths["upstream-pind"]
	if !ok {
		t.Fatalf("load-pind 未登记 upstream-pind：%v", loader.InputPaths)
	}
	if !strings.HasSuffix(path, "bundle/linux-amd64/images/runtime-pind-debian.tar") {
		t.Errorf("input path = %q", path)
	}
	// 其它阶段不引用它 → 不登记（load-pind 每个 target 各有一个，都登记）
	for _, st := range p.Stages {
		if strings.HasPrefix(st.Name, "load-pind@") {
			continue
		}
		if _, ok := st.InputPaths["upstream-pind"]; ok {
			t.Errorf("stage %q 不该登记 upstream-pind", st.Name)
		}
	}
}
