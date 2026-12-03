package executors

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"

	"bksmartpacker/pkg/container"
	"bksmartpacker/pkg/env"
	"bksmartpacker/pkg/log"
	"bksmartpacker/pkg/plan"
	"bksmartpacker/pkg/smartpkg"
	"bksmartpacker/pkg/source"
	"bksmartpacker/pkg/utils"
)

// ContainerExecutor 使用 docker 或 podman 执行构建计划。
type ContainerExecutor struct {
	plan            plan.BuildPlan
	runtime         container.Config
	cnbBuilderImage string
	runImageArchive string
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
	if err := e.prepareRunImage(ctx); err != nil {
		return errors.Wrap(err, "failed to prepare run image")
	}

	if e.plan.PackagingVersion == plan.PackagingVersionV2 {
		for _, group := range e.plan.Groups {
			log.Info("[3/6] build", "module", group.ModuleName)
			if err := e.buildGroup(ctx, group); err != nil {
				return errors.Wrapf(err, "failed to build group<%s>", group.ModuleName)
			}
			log.Info("[4/6] export", "module", group.ModuleName)
			if err := e.exportGroupImage(ctx, group); err != nil {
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
		if err := e.buildStep(ctx, step); err != nil {
			return errors.Wrapf(err, "failed to build module<%s>", step.ModuleName)
		}
		log.Info("[4/6] export", "module", step.ModuleName)
		if err := e.exportImageLayer(ctx, step); err != nil {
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
	if err := tarDir(dir, tarPath); err != nil {
		return err
	}

	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	return e.outerCLI().Import(ctx, container.ImportOptions{
		Platform: e.runtime.Platform,
		Image:    fakeRunnerImage(e.runtime.Platform),
		Stdin:    f,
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

func (e *ContainerExecutor) buildStep(ctx context.Context, step *plan.ModuleBuildStep) error {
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

func (e *ContainerExecutor) buildGroup(ctx context.Context, group *plan.ModuleBuildGroup) error {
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
	} else if err := utils.Copy(in.Src, sourcePath); err != nil {
		return errors.Wrap(err, "failed to copy source archive")
	}

	platformDir := e.workspace.PlatformDir()
	if err := os.RemoveAll(platformDir); err != nil {
		return errors.Wrap(err, "failed to reset platform dir")
	}
	if err := os.MkdirAll(platformDir, 0o755); err != nil {
		return errors.Wrap(err, "failed to create platform dir")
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

// buildRunOptions 只从这里产生容器参数；业务代码不拼 argv。
func (e *ContainerExecutor) buildRunOptions(in buildInput) container.RunOptions {
	o := container.RunOptions{
		Name:       in.RunName,
		Image:      e.cnbBuilderImage,
		AutoRemove: true,
	}
	env := func(key, value string) { o.Env = append(o.Env, key+"="+value) }
	bind := func(source, target string, readOnly bool) {
		o.Mounts = append(o.Mounts, container.Mount{Type: container.MountTypeBind, Source: source, Target: target, ReadOnly: readOnly})
	}

	env(container.EnvRequiredBuildpacks, in.RequiredBuildpacks)
	env(container.EnvOutputImage, in.OutputImage)
	env(container.EnvRunImage, fakeRunnerImage(e.runtime.Platform))
	env(container.EnvSourceGetURL, fileURL(e.workspace.SourceContainerPath()))
	env(container.EnvUseDockerDaemon, "1")
	env(container.EnvPlatformAPI, "0.11")
	env(container.EnvCNBBuildpackAliases, e.runtime.BuildpackAliases)

	if in.CacheRegistry != "" {
		cacheImage := strings.Join([]string{in.CacheRegistry, e.plan.AppCode, in.Name}, "/") + cacheImageTag
		env(container.EnvCacheImage, cacheImage)
		if in.RegistryAuth != "" {
			env(container.EnvRegistryAuth, in.RegistryAuth)
		}
	}
	if pf := e.runtime.Platform; pf != "" {
		o.Platform = containerPlatform(pf)
		osName, arch := splitPlatform(pf)
		env(container.EnvTargetOS, osName)
		env(container.EnvTargetArch, arch)
	}
	bind(e.workspace.Host, e.workspace.Container, false)
	bind(e.runtime.Inner.Socket, container.DockerSocketContainerPath, false)
	env(container.EnvDockerHost, container.DockerHostURL)
	if e.runtime.BuilderUser != "" {
		o.User = e.runtime.BuilderUser
	}
	if e.runtime.BuilderUserNS != "" {
		o.Userns = e.runtime.BuilderUserNS
	}
	bind(e.workspace.PlatformDir(), e.workspace.PlatformContainerPath(), true)
	bind(e.workspace.AppDir(), WorkspaceAppMount, false)
	if e.runtime.Cache.Enabled() && !hasMountTarget(e.runtime.ExtraMounts, e.runtime.Cache.ContainerPath) {
		bind(e.runtime.Cache.HostPath, e.runtime.Cache.ContainerPath, false)
		env(container.EnvCacheDir, e.runtime.Cache.ContainerPath)
	}
	if e.runtime.ExportMode == container.ExportDaemon {
		env(container.EnvCNBExportMode, string(container.ExportDaemon))
	} else {
		env(container.EnvCNBExportMode, string(container.ExportLayout))
		env(container.EnvLayerArchive, e.workspace.LayerContainerPath(in.ArchiveName))
	}
	if e.runImageArchive != "" {
		env(container.EnvRunImageArchive, e.workspace.RunImageContainerPath())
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

func fileURL(pathname string) string {
	u := &url.URL{Scheme: "file", Path: pathname}
	return u.String()
}

func hasMountTarget(mounts []string, target string) bool {
	for _, mount := range mounts {
		if strings.Contains(mount, "target="+target) {
			return true
		}
	}
	return false
}

func (e *ContainerExecutor) ensureRuntime(ctx context.Context) error {
	if e.runtime.Driver != container.DriverManaged {
		return nil
	}
	if e.runtime.RuntimeImage != "" {
		return e.startSidecar(ctx)
	}
	if _, err := os.Stat(e.runtime.Inner.Socket); err != nil {
		return errors.Wrapf(err, "managed runtime socket %s is not ready; set BKS_RUNTIME_IMAGE to start a sidecar", e.runtime.Inner.Socket)
	}
	if !e.runtimeHealthy(ctx) {
		return fmt.Errorf("managed runtime socket %s exists but is not healthy", e.runtime.Inner.Socket)
	}
	return nil
}

func loadedImageName(output string) string {
	for line := range strings.SplitSeq(output, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "Loaded image:"); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (e *ContainerExecutor) prepareRunImage(ctx context.Context) error {
	if e.runImageArchive != "" {
		if e.runImageArchive != e.workspace.RunImagePath() {
			if err := utils.Copy(e.runImageArchive, e.workspace.RunImagePath()); err != nil {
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
	return e.loadRunImageIntoInner(ctx, fakeRunnerImage(e.runtime.Platform))
}

// loadRunImageIntoInner 在 daemon 导出模式下把 run image 放进 inner runtime。
// imageName 非空时确保加载后的镜像有可引用的 tag。
func (e *ContainerExecutor) loadRunImageIntoInner(ctx context.Context, imageName string) error {
	if e.runtime.ExportMode != container.ExportDaemon {
		return nil
	}
	cli := e.innerCLI()
	output, err := cli.Output(ctx, "image", "load", "-i", e.runImageArchive)
	if err != nil {
		return errors.Wrap(err, "failed to load run image into inner runtime")
	}
	log.Info("load run image into inner runtime", "output", strings.TrimSpace(output))
	if imageName == "" {
		return nil
	}
	// docker load 可能把镜像保存为 localhost/name，需要显式补上无前缀 tag。
	source := loadedImageName(output)
	if source == "" {
		ids, listErr := cli.Images(ctx)
		if listErr != nil || len(ids) == 0 {
			return errors.Wrapf(errors.New("loaded image name not found"), "run image %s not found in inner runtime after load", imageName)
		}
		source = ids[0]
	}
	if tagErr := cli.Tag(ctx, source, imageName); tagErr != nil {
		return errors.Wrapf(tagErr, "failed to tag run image %s from %s", imageName, source)
	}
	log.Info("tag run image in inner runtime", "source", source, "image", imageName)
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
		if err := utils.Copy(produced, filepath.Join(e.workspace.OutDir(), archiveName)); err != nil {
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

func (e *ContainerExecutor) exportImageLayer(ctx context.Context, step *plan.ModuleBuildStep) error {
	return e.exportArchive(ctx, step.ModuleName+".tgz", step.OutputImage())
}

func (e *ContainerExecutor) exportGroupImage(ctx context.Context, group *plan.ModuleBuildGroup) error {
	return e.exportArchive(ctx, group.OutputImageTarName, group.OutputImage())
}

func (e *ContainerExecutor) buildSMartPackageV2(_ context.Context) error {
	if e.plan.Architecture == "" {
		if pf := e.runtime.Platform; pf != "" {
			_, arch := splitPlatform(pf)
			e.plan.Architecture = arch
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
		if err := utils.Copy(artifactPath, filepath.Join(out, smartpkg.ArtifactFile)); err != nil {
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
		if err := utils.Copy(filepath.Join(e.plan.Src, e.plan.LogoFileName), filepath.Join(out, e.plan.LogoFileName)); err != nil {
			return errors.Wrapf(err, "failed to copy logo %s", e.plan.LogoFileName)
		}
	}
	return nil
}

func (e *ContainerExecutor) packPackage(out string) error {
	if err := os.RemoveAll(e.plan.Dest); err != nil {
		return errors.Wrap(err, "failed to reset dest")
	}
	if err := utils.PackDirTarGz(out, e.plan.Dest); err != nil {
		return errors.Wrap(err, "failed to archive package")
	}
	return nil
}

// tarDir 把目录打包成 tar（供 image import 使用）。
func tarDir(src, dest string) error {
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	tw := tar.NewWriter(out)
	defer func() { _ = tw.Close() }()

	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if path == dest {
			return nil // 不要把自己打进 tar
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		hdr := &tar.Header{Name: rel, Mode: 0o644, Size: info.Size()}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = io.Copy(tw, f)
		return err
	})
}

// exportFakeRunnerArchive 把 fake runner 导出为 docker-archive，供容器内使用。
func (e *ContainerExecutor) exportFakeRunnerArchive(ctx context.Context) error {
	path := e.workspace.RunImagePath()
	if err := e.outerCLI().Save(ctx, container.SaveOptions{
		Images:  []string{fakeRunnerImage(e.runtime.Platform)},
		Archive: path,
		Format:  container.FormatDockerArchive,
	}); err != nil {
		return err
	}
	e.runImageArchive = path
	return nil
}

// splitPlatform 拆分 os/arch。
func containerPlatform(platform string) string {
	return strings.ReplaceAll(platform, "-", "/")
}

func splitPlatform(p string) (string, string) {
	if osName, arch, ok := strings.Cut(p, "/"); ok {
		return osName, arch
	}
	if osName, arch, ok := strings.Cut(p, "-"); ok {
		return osName, arch
	}
	return "linux", p
}

// fakeRunnerImage 按目标平台返回 fake runner 镜像名，避免架构间互相覆盖。
func fakeRunnerImage(platform string) string {
	if pf := platform; pf != "" {
		return cnbFakeRunnerImageBase + ":" + strings.ReplaceAll(pf, "/", "-")
	}
	return cnbFakeRunnerImageBase + ":latest"
}
