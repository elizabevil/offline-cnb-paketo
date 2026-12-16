package executors

import (
	"bksmartpacker/pkg/archive"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"

	"bksmartpacker/pkg/container"
	"bksmartpacker/pkg/env"
	"bksmartpacker/pkg/fsutil"
	"bksmartpacker/pkg/log"
	"bksmartpacker/pkg/model"
	"bksmartpacker/pkg/plan"
	"bksmartpacker/pkg/smartpkg"
	"bksmartpacker/pkg/source"
)

// ContainerExecutor 使用 docker 或 podman 执行构建计划。
type ContainerExecutor struct {
	plan            plan.BuildPlan
	runtime         container.Config
	cnbBuilderImage string
	builderPlatform model.Platform
	builderLabels   map[string]string
	cacheTarget     string
	runImageArchive string
	wheelsDir       string
	workspace       *Workspace
	sidecarName     string
	sidecarStarted  bool
}

func (e *ContainerExecutor) outerCLI() *container.Client {
	return container.NewClient(e.runtime.Outer.Backend, e.runtime.Outer.Binary, "")
}

func (e *ContainerExecutor) innerCLI() *container.Client {
	return container.NewClient(e.runtime.Inner.Backend, e.runtime.Inner.Binary, e.runtime.Inner.Socket)
}

// NewContainerExecutor 使用已解析的运行时配置创建执行器。
func NewContainerExecutor(buildPlan plan.BuildPlan, runtimeCfg container.Config) (*ContainerExecutor, error) {
	if err := runtimeCfg.Validate(); err != nil {
		return nil, errors.Wrap(err, "invalid runtime configuration")
	}
	builderImage := DefaultCNBBuilderImage
	if buildPlan.BuilderImage != "" {
		builderImage = buildPlan.BuilderImage
	}
	log.Info("container runtime", "driver", runtimeCfg.Driver, "environment", runtimeCfg.Environment, "outer", runtimeCfg.Outer.Backend, "outer_binary", runtimeCfg.Outer.Binary, "inner", runtimeCfg.Inner.Backend, "inner_binary", runtimeCfg.Inner.Binary, "inner_socket", runtimeCfg.Inner.Socket, "export", runtimeCfg.ExportMode)
	return &ContainerExecutor{
		plan:            buildPlan,
		runtime:         runtimeCfg,
		cnbBuilderImage: builderImage,
		runImageArchive: runtimeCfg.RunImageArchive,
	}, nil
}

// Execute 使用选中的容器运行时执行构建计划。
func (e *ContainerExecutor) Execute(ctx context.Context) error {
	if err := e.validateRuntime(ctx); err != nil {
		return err
	}
	if err := e.prepareWheels(); err != nil {
		return err
	}
	err := e.execute(ctx)
	if err != nil {
		log.Error("✗ failed")
		return err
	}
	log.Info("✓ done")
	return nil
}

func (e *ContainerExecutor) execute(ctx context.Context) error {
	workspace, err := NewWorkspace(e.runtime.Workspace)
	if err != nil {
		return err
	}
	e.workspace = workspace
	defer func() { _ = workspace.Close() }()

	log.Info("[1/6] runtime", "driver", e.runtime.Driver)
	if err := e.ensureRuntime(ctx); err != nil {
		return err
	}
	defer e.stopSidecar(ctx)
	if e.runtime.BuilderUser != "" {
		if err := os.Chmod(e.runtime.Inner.Socket, 0o666); err != nil {
			return errors.Wrap(err, "failed to make runtime socket accessible to builder user")
		}
	}
	if e.runtime.Driver == container.DriverManaged {
		cacheBefore := e.snapshotRuntimeCache(ctx)
		defer e.reportRuntimeCache(ctx, cacheBefore)
	}
	log.Info("[2/6] run-image")
	e.inspectBuilderImage(ctx)
	if err := e.prepareRunImage(ctx); err != nil {
		return errors.Wrap(err, "failed to prepare run image")
	}

	if e.plan.PackagingVersion == plan.PackagingVersionV2 {
		for _, group := range e.plan.Groups {
			log.Info("[3/6] build", "module", group.ModuleName)
			if err := e.buildGroupV2(ctx, group); err != nil {
				return errors.Wrapf(err, "failed to build group<%s>", group.ModuleName)
			}
			log.Info("[4/6] export", "module", group.ModuleName)
			if err := e.exportGroupImageV2(ctx, group); err != nil {
				return errors.Wrapf(err, "failed to export image of group<%s>", group.ModuleName)
			}
		}
		log.Info("[5/6] package")
		if err := e.buildSMartPackageV2(ctx); err != nil {
			return err
		}
		return nil
	}
	for _, step := range e.plan.Steps {
		log.Info("[3/6] build", "module", step.ModuleName)
		if err := e.buildStepV1(ctx, step); err != nil {
			return errors.Wrapf(err, "failed to build module<%s>", step.ModuleName)
		}
		log.Info("[4/6] export", "module", step.ModuleName)
		if err := e.exportImageLayerV1(ctx, step); err != nil {
			return errors.Wrapf(err, "failed to export image of module<%s>", step.ModuleName)
		}
	}
	log.Info("[5/6] package")
	if err := e.buildSMartPackageV1(ctx); err != nil {
		return err
	}
	return nil
}

func (e *ContainerExecutor) prepareFakeRunner(ctx context.Context) error {
	image := container.FakeRunnerImage(e.runtime.Platform)
	// fake runner 内容固定且按平台打 tag：已存在时直接复用。
	// 每次重新 import 都会生成新的 image ID，把同 tag 的旧镜像变成 <none>。
	if exists, err := e.outerCLI().ImageExists(ctx, image); err == nil && exists {
		log.Info("reuse fake runner", "image", image)
		return nil
	}

	// 用 image import 构造只有一层的空镜像：
	// FROM scratch + COPY 在部分运行时会得到 0 层镜像，
	// exporter 需要 run image 的 top layer，0 层会报 "image has no layers"。
	dir, err := os.MkdirTemp("", "fake-runner")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	keep := filepath.Join(dir, "keep")
	if err := os.WriteFile(keep, []byte{}, 0o644); err != nil {
		return err
	}
	tarPath := filepath.Join(dir, "rootfs.tar")
	if err := archive.TarDir(dir, tarPath); err != nil {
		return err
	}

	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	return e.outerCLI().Import(ctx, container.ImportOptions{
		Platform: e.runtime.Platform,
		Image:    image,
		Stdin:    f,
		Labels:   e.builderLabels,
	})
}

type buildInput struct {
	Name               string
	RunName            string
	Src                string
	Procfile           string
	RequiredBuildpacks string
	OutputImage        string
	ArchiveName        string
	CacheRegistry      string
	RegistryAuth       string
	Envs               map[string]string
}

func (e *ContainerExecutor) buildStepV1(ctx context.Context, step *plan.ModuleBuildStep) error {
	return e.runBuild(ctx, buildInput{
		Name:               step.ModuleName,
		Src:                step.Src,
		Procfile:           step.Procfile,
		RequiredBuildpacks: step.RequiredBuildpacks(),
		OutputImage:        step.OutputImage(),
		ArchiveName:        step.ModuleName + ".tgz",
		CacheRegistry:      step.CacheRegistry,
		RegistryAuth:       step.RegistryAuth,
		Envs:               step.Envs,
	})
}

func (e *ContainerExecutor) buildGroupV2(ctx context.Context, group *plan.ModuleBuildGroup) error {
	return e.runBuild(ctx, buildInput{
		Name:               group.ModuleName,
		Src:                group.Src,
		Procfile:           group.Procfile,
		RequiredBuildpacks: group.RequiredBuildpacks(),
		OutputImage:        group.OutputImage(),
		ArchiveName:        group.OutputImageTarName,
		CacheRegistry:      group.CacheRegistry,
		RegistryAuth:       group.RegistryAuth,
		Envs:               group.Envs,
	})
}

// wheelsContainerPath 是 wheel 目录（BKS_WHEELS_DIR）在构建容器内的只读挂载点。
// 与其它构建期只读资产一致，统一在 /cnb/share/ 下（见 DES-003-builder-filesystem.md）。
const wheelsContainerPath = "/cnb/share/wheels"

// prepareWheels 校验 BKS_WHEELS_DIR，校验通过后只读挂载进构建容器。
func (e *ContainerExecutor) prepareWheels() error {
	dir := strings.TrimSpace(e.runtime.WheelsDir)
	if dir == "" {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return errors.Wrap(err, "BKS_WHEELS_DIR 不可用: "+dir)
	}
	if !info.IsDir() {
		return errors.Errorf("BKS_WHEELS_DIR 不是目录: %s", dir)
	}
	e.wheelsDir = dir
	return nil
}

// runBuild 执行一次 builder 构建；v1 每模块调用一次，v2 每构建组调用一次。
func (e *ContainerExecutor) runBuild(ctx context.Context, in buildInput) error {
	info, err := os.Stat(in.Src)
	if err != nil {
		return errors.Wrap(err, "src is not found")
	}

	sourcePath := e.workspace.SourcePath()
	if info.IsDir() {
		if err := source.Build(in.Src, in.Procfile, sourcePath); err != nil {
			return errors.Wrap(err, "failed to archive src")
		}
	} else if err := fsutil.Copy(in.Src, sourcePath); err != nil {
		return errors.Wrap(err, "failed to copy source archive")
	}

	platformDir := e.workspace.PlatformDir()
	if err := os.RemoveAll(platformDir); err != nil {
		return errors.Wrap(err, "failed to reset platform dir")
	}
	if err := os.MkdirAll(platformDir, 0o755); err != nil {
		return errors.Wrap(err, "failed to create platform dir")
	}
	if in.Envs == nil {
		in.Envs = map[string]string{}
	}
	if e.wheelsDir != "" {
		if _, ok := in.Envs[env.PyWheelsRoot]; !ok {
			in.Envs[env.PyWheelsRoot] = wheelsContainerPath
		}
	}
	// 缓存 target 由平台下发：buildpack 读它，不再自己算
	if e.cacheTarget != "" {
		in.Envs[env.CacheTarget] = e.cacheTarget
	}
	if err := env.WritePlatform(platformDir, in.Envs); err != nil {
		return errors.Wrap(err, "failed to write platform env")
	}

	in.RunName = buildContainerName(e.plan.AppCode, in.Name)
	opts := e.buildRunOptions(in)
	log.Info("执行云原生构建", "name", opts.Name, "image", opts.Image)
	err = e.outerCLI().Run(ctx, opts)
	if err != nil || ctx.Err() != nil {
		e.removeContainer(ctx, in.RunName)
	}
	return err
}

// inspectBuilderImage 读取 builder 镜像的平台、distro label 与 libc。
// 壳只由 --builder-image 决定：平台查得到就钉住，查不到（清单型镜像）就不猜。
func (e *ContainerExecutor) inspectBuilderImage(ctx context.Context) {
	info, err := e.outerCLI().ImageInspect(ctx, e.cnbBuilderImage)
	if err != nil {
		return
	}
	e.builderPlatform = info.Platform
	if info.Platform.Valid() {
		log.Info("builder image platform", "image", e.cnbBuilderImage, "platform", info.Platform.Slash())
	}
	e.builderLabels = distroLabels(info.Labels)
	e.cacheTarget = cacheTarget(info.Platform, info.Env[env.BuilderLibc])
	e.warnPlatformMismatch()
}

// warnPlatformMismatch 目标平台与 builder 镜像架构不一致时告警。
// 两者不同是合法组合（交叉编译）：工具链跟壳走，产物架构跟构建命令走。
func (e *ContainerExecutor) warnPlatformMismatch() {
	target := e.runtime.Platform
	if !target.Valid() || !e.builderPlatform.Valid() {
		return
	}
	if target.Arch != e.builderPlatform.Arch {
		log.Warn("目标平台与 builder 镜像架构不同（按交叉编译处理）",
			"target", target.Slash(), "builder", e.builderPlatform.Slash())
	}
}

// cacheTarget 算缓存 target linux-<arch>-<libc>。
// 两者都取自 builder 镜像：工具链（SDK/解释器/运行时）在壳里跑，必须与壳同架构；
// libc 是镜像属性。镜像没声明 libc 时返回空串，由 buildpack 自行判定。
func cacheTarget(platform model.Platform, libc string) string {
	if !platform.Valid() || libc == "" {
		return ""
	}
	return platform.OS + "-" + platform.Arch + "-" + libc
}

// distroLabels 取 distro label 抄给 fake run image，
// 免得 lifecycle 报 "target distro name/version labels not found"。
func distroLabels(all map[string]string) map[string]string {
	out := map[string]string{}
	for _, key := range []string{"io.buildpacks.base.distro.name", "io.buildpacks.base.distro.version"} {
		if v := all[key]; v != "" {
			out[key] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// buildRunOptions 只从这里产生容器参数；业务代码不拼 argv。
func (e *ContainerExecutor) buildRunOptions(in buildInput) container.RunOptions {
	o := container.RunOptions{
		Name:       in.RunName,
		Image:      e.cnbBuilderImage,
		AutoRemove: true,
	}
	setEnv := func(key, value string) { o.Env = append(o.Env, key+"="+value) }
	bind := func(source, target string, readOnly bool) {
		o.Mounts = append(o.Mounts, container.Mount{Type: container.MountTypeBind, Source: source, Target: target, ReadOnly: readOnly})
	}

	setEnv(env.RequiredBuildpacks, in.RequiredBuildpacks)
	setEnv(env.OutputImage, in.OutputImage)
	setEnv(env.RunImage, container.FakeRunnerImage(e.runtime.Platform))
	setEnv(env.SourceGetURL, e.workspace.SourceURL())
	setEnv(env.UseDockerDaemon, "1")
	setEnv(env.PlatformAPI, "0.11")
	setEnv(env.CNBBuildpackAliases, e.runtime.BuildpackAliases)

	if in.CacheRegistry != "" {
		cacheImage := strings.Join([]string{in.CacheRegistry, e.plan.AppCode, in.Name}, "/") + cacheImageTag
		setEnv(env.CacheImage, cacheImage)
		if in.RegistryAuth != "" {
			setEnv(env.RegistryAuth, in.RegistryAuth)
		}
	}
	// 目标平台 → CNB_TARGET_*；不指定就不注入，由容器内 uname -m 决定
	if pf := e.runtime.Platform; pf.Valid() {
		setEnv(env.TargetOS, pf.OS)
		setEnv(env.TargetArch, pf.Arch)
	}
	// 壳平台：按 builder 镜像自身架构，不受目标平台影响
	o.Platform = e.builderPlatform
	bind(e.workspace.Host, e.workspace.Container, false)
	bind(e.runtime.Inner.Socket, container.DockerSocketContainerPath, false)
	setEnv(env.DockerHost, container.DockerHostURL)
	if e.runtime.BuilderUser != "" {
		o.User = e.runtime.BuilderUser
	}
	if e.runtime.BuilderUserNS != "" {
		o.Userns = e.runtime.BuilderUserNS
	}
	bind(e.workspace.PlatformDir(), e.workspace.PlatformContainerPath(), true)
	bind(e.workspace.AppDir(), WorkspaceAppMount, false)
	if e.runtime.Cache.Enabled() && !hasMountTarget(e.runtime.ExtraMountSpecs, e.runtime.Cache.ContainerPath) {
		bind(e.runtime.Cache.HostPath, e.runtime.Cache.ContainerPath, false)
		setEnv(env.CacheContainerDir, e.runtime.Cache.ContainerPath)
	}
	if e.wheelsDir != "" {
		bind(e.wheelsDir, wheelsContainerPath, true)
		setEnv(env.PyWheelsRoot, wheelsContainerPath)
	}
	if e.runtime.ExportMode == container.ExportDaemon {
		setEnv(env.CNBExportMode, string(container.ExportDaemon))
	} else {
		setEnv(env.CNBExportMode, string(container.ExportLayout))
		setEnv(env.LayerArchive, e.workspace.LayerContainerPath(in.ArchiveName))
	}
	if e.runImageArchive != "" {
		setEnv(env.RunImageArchive, e.workspace.RunImageContainerPath())
	}
	if e.runtime.Network != "" {
		o.Network = e.runtime.Network
	}
	o.ExtraArgs = e.runtime.ExtraMounts
	return o
}

const (
	containerCleanupTimeout = 30 * time.Second
	cacheImageTag           = ":cnb-build-cache"
)

func buildContainerName(appCode, module string) string {
	return strings.Join([]string{
		"cnb-build", appCode, module,
		strconv.FormatInt(time.Now().UnixNano(), 36),
	}, "-")
}

func (e *ContainerExecutor) removeContainer(ctx context.Context, name string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), containerCleanupTimeout)
	defer cancel()
	_ = e.outerCLI().Remove(cleanupCtx, name)
}

func hasMountTarget(mounts []container.Mount, target string) bool {
	for _, mount := range mounts {
		if mount.Target == target {
			return true
		}
	}
	return false
}

func (e *ContainerExecutor) validateRuntime(ctx context.Context) error {
	if e.runtime.Driver != container.DriverManaged || e.runtime.RuntimeImage != "" {
		return nil
	}
	if _, err := os.Stat(e.runtime.Inner.Socket); err != nil {
		return errors.Wrapf(err, "managed runtime socket %s is not ready; set BKS_RUNTIME_IMAGE to start a sidecar", e.runtime.Inner.Socket)
	}
	if !e.runtimeHealthy(ctx) {
		return fmt.Errorf("managed runtime socket %s exists but is not healthy", e.runtime.Inner.Socket)
	}
	return nil
}

func (e *ContainerExecutor) ensureRuntime(ctx context.Context) error {
	if e.runtime.Driver != container.DriverManaged {
		return nil
	}
	if e.runtime.RuntimeImage != "" {
		return e.startSidecar(ctx)
	}
	return nil
}

func (e *ContainerExecutor) prepareRunImage(ctx context.Context) error {
	if e.runImageArchive != "" {
		if e.runImageArchive != e.workspace.RunImagePath() {
			if err := fsutil.Copy(e.runImageArchive, e.workspace.RunImagePath()); err != nil {
				return errors.Wrap(err, "failed to copy run image archive")
			}
		}
		e.runImageArchive = e.workspace.RunImagePath()
		return e.loadRunImageIntoInner(ctx, "")
	}
	if err := e.prepareFakeRunner(ctx); err != nil {
		return errors.Wrap(err, "failed to build fake runner")
	}
	if err := e.exportFakeRunnerArchive(ctx); err != nil {
		return errors.Wrap(err, "failed to export fake runner")
	}
	return e.loadRunImageIntoInner(ctx, container.FakeRunnerImage(e.runtime.Platform))
}

// loadRunImageIntoInner 在 daemon 导出模式下把 run image 放进 inner runtime。
// imageName 非空时确保加载后的镜像有可引用的 tag。
func (e *ContainerExecutor) loadRunImageIntoInner(ctx context.Context, imageName string) error {
	if e.runtime.ExportMode != container.ExportDaemon {
		return nil
	}
	// 调用方已经知道目标引用；不解析 docker/podman 的人类输出。
	if err := e.innerCLI().LoadAs(ctx, e.runImageArchive, imageName); err != nil {
		return errors.Wrap(err, "failed to load run image into inner runtime")
	}
	if imageName != "" {
		log.Info("loaded run image into inner runtime", "image", imageName)
	}
	return nil
}

func (e *ContainerExecutor) exportArchive(ctx context.Context, archiveName, image string) error {
	layerDir := e.workspace.LayersDir()
	if err := os.MkdirAll(layerDir, 0o755); err != nil {
		return err
	}
	produced := filepath.Join(layerDir, archiveName)
	if fi, err := os.Stat(produced); err == nil && fi.Size() > 0 {
		fmt.Printf("using layer archive from cnb: %s\n", produced)
		if err := fsutil.Copy(produced, filepath.Join(e.workspace.OutDir(), archiveName)); err != nil {
			return err
		}
		return os.Remove(produced)
	}
	format := container.FormatOCIArchive
	if e.runtime.ExportMode == container.ExportDaemon || e.runtime.Inner.Backend == container.BackendDocker {
		format = container.FormatDockerArchive
	}
	return e.innerCLI().Save(ctx, container.SaveOptions{
		Images:  []string{image},
		Archive: filepath.Join(e.workspace.OutDir(), archiveName),
		Format:  format,
	})
}

func (e *ContainerExecutor) exportImageLayerV1(ctx context.Context, step *plan.ModuleBuildStep) error {
	return e.exportArchive(ctx, step.ModuleName+".tgz", step.OutputImage())
}

func (e *ContainerExecutor) exportGroupImageV2(ctx context.Context, group *plan.ModuleBuildGroup) error {
	return e.exportArchive(ctx, group.OutputImageTarName, group.OutputImage())
}

func (e *ContainerExecutor) buildSMartPackageV2(_ context.Context) error {
	if e.plan.Architecture == "" {
		if pf := e.runtime.Platform; pf.Valid() {
			e.plan.Architecture = pf.Arch
		} else {
			e.plan.Architecture = runtime.GOARCH
		}
	}
	out := e.workspace.OutDir()
	if err := e.writeCommonPackageFiles(out); err != nil {
		return err
	}
	artifact, err := plan.BuildArtifactJSON(&e.plan)
	if err != nil {
		return errors.Wrap(err, "failed to build artifact.json")
	}
	if err := os.WriteFile(filepath.Join(out, smartpkg.ArtifactFile), artifact, 0o644); err != nil {
		return errors.Wrap(err, "failed to write artifact.json")
	}
	for _, group := range e.plan.Groups {
		p := filepath.Join(out, group.OutputImageTarName)
		if fi, err := os.Stat(p); err != nil || fi.Size() == 0 {
			return errors.Errorf("image tar %s is missing or empty", group.OutputImageTarName)
		}
	}
	return e.packPackage(out)
}

func (e *ContainerExecutor) buildSMartPackageV1(_ context.Context) error {
	out := e.workspace.OutDir()
	if err := e.writeCommonPackageFiles(out); err != nil {
		return err
	}

	artifactPath := filepath.Join(e.plan.Src, smartpkg.ArtifactFile)
	if _, err := os.Stat(artifactPath); err == nil {
		if err := fsutil.Copy(artifactPath, filepath.Join(out, smartpkg.ArtifactFile)); err != nil {
			return errors.Wrap(err, "failed to copy artifact.json")
		}
	}

	return e.packPackage(out)
}

func (e *ContainerExecutor) writeCommonPackageFiles(out string) error {
	if err := os.WriteFile(filepath.Join(out, smartpkg.DescriptorFile), []byte(e.plan.AppDescContent), 0o644); err != nil {
		return errors.Wrap(err, "failed to write app_desc.yaml")
	}
	if err := os.WriteFile(filepath.Join(out, smartpkg.VersionFile), []byte(smartpkg.PackageVersion), 0o644); err != nil {
		return errors.Wrap(err, "failed to write .Version")
	}
	if e.plan.LogoFileName != "" {
		if err := fsutil.Copy(filepath.Join(e.plan.Src, e.plan.LogoFileName), filepath.Join(out, e.plan.LogoFileName)); err != nil {
			return errors.Wrapf(err, "failed to copy logo %s", e.plan.LogoFileName)
		}
	}
	return nil
}

func (e *ContainerExecutor) packPackage(out string) error {
	if err := os.RemoveAll(e.plan.Dest); err != nil {
		return errors.Wrap(err, "failed to reset dest")
	}
	if err := archive.PackDirTarGz(out, e.plan.Dest); err != nil {
		return errors.Wrap(err, "failed to archive package")
	}
	return nil
}

// exportFakeRunnerArchive 把 fake runner 导出为 docker-archive，供容器内使用。
func (e *ContainerExecutor) exportFakeRunnerArchive(ctx context.Context) error {
	path := e.workspace.RunImagePath()
	if err := e.outerCLI().Save(ctx, container.SaveOptions{
		Images:  []string{container.FakeRunnerImage(e.runtime.Platform)},
		Archive: path,
		Format:  container.FormatDockerArchive,
	}); err != nil {
		return err
	}
	e.runImageArchive = path
	return nil
}
