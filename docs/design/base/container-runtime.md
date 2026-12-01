# 容器运行时抽象方案

> 状态：**方案，待实施**。
> 目标：`cnb` 同时支持 podman / docker / 多架构，不绑定 SDK，不在 shell 里拼接命令。

## 1. 背景

当前脚本的问题：

- `docker/runtime/load.sh` 只支持 podman
- `tests/images/lib.sh` 只支持 podman
- `tests/managed.sh` 里 podman/docker 分支各写一套
- 多架构构建和 manifest 没有统一入口
- shell 里出现命令字符串拼接

这些问题不是 justfile 能解决的。justfile 仍是入口，运行时差异应进入 `cnb`。

## 2. 目标

| 目标 | 说明 |
|---|---|
| 双 runtime | podman、docker 通过同一接口调用 |
| 多架构 | build / load / run / push / manifest 支持 `--platform` |
| 无 SDK | 默认不引入 Docker/Podman Go SDK |
| 无 shell 拼接 | 只使用 `exec.Command` + argv |
| 可测试 | 用 fake CLI 做单测，不依赖真实 daemon |
| 可诊断 | 记录最终 argv、退出码、stderr |
| 兼容现有入口 | justfile、pipeline 继续可用 |

## 3. 非目标

- 不实现容器运行时
- 不替代 buildah/podman/docker
- 不在 cnb 内处理 registry 凭证
- 不引入 cgo
- 不把 buildx 的全部能力搬进 cnb

## 4. 总体架构

```text
justfile
  ↓
cnb image ...
  ↓
internal/container
  ├── Runtime 接口
  ├── podman 实现
  ├── docker 实现
  └── exec 执行器
  ↓
宿主机 podman / docker
```

## 5. 包结构

```text
script/tools/cnb/internal/container/
├── runtime.go      # 接口与通用类型
├── factory.go      # CLI 检测与构造
├── exec.go         # argv、env、timeout、输出
├── podman.go
├── docker.go
├── json.go         # JSON 输出解析
└── fake.go         # 测试替身
```

CLI：

```text
script/tools/cnb/internal/cli/cmd_image_load.go
script/tools/cnb/internal/cli/cmd_image_save.go
script/tools/cnb/internal/cli/cmd_image_run.go
script/tools/cnb/internal/cli/cmd_image_inspect.go
script/tools/cnb/internal/cli/cmd_image_push.go
script/tools/cnb/internal/cli/cmd_image_manifest.go
```

## 6. Runtime 接口

```go
type Runtime interface {
    Name() string
    Load(ctx context.Context, archive string) error
    Save(ctx context.Context, image, archive string) error
    Run(ctx context.Context, opts RunOptions) error
    Inspect(ctx context.Context, image string) (ImageInfo, error)
    Push(ctx context.Context, image string) error
    Manifest(ctx context.Context, opts ManifestOptions) error
}
```

通用类型：

```go
type RunOptions struct {
    Image     string
    Name      string
    Platform  string
    Privileged bool
    Mounts    []Mount
    Env       []string
    Socket    string
    Detach    bool
}

type Mount struct {
    Source string
    Target string
    ReadOnly bool
}

type ManifestOptions struct {
    Name      string
    Images    []string
    Platforms []string
    Push      bool
    Registry  string
}
```

## 7. 选择运行时

优先级：

```text
--cli
  > CNB_CONTAINER_CLI
  > podman
  > docker
```

```go
func Detect(requested string) (Runtime, error)
```

规则：

- 显式指定但不存在 → 报错，不静默回退
- 自动检测按顺序找 `exec.LookPath`
- 都找不到 → 明确错误
- 记录最终选择的 CLI 与版本

## 8. 执行器

```go
type Exec struct {
    Path    string
    Env     []string
    Timeout time.Duration
    Log     Logger
}

func (e *Exec) Run(ctx context.Context, args ...string) (stdout, stderr []byte, err error)
```

约束：

- 只使用 argv，**禁止 `sh -c`**
- 路径、镜像名作为独立参数
- 统一超时
- 捕获 stdout/stderr
- 非零退出码返回 `ExitError`
- 日志记录 argv，但敏感变量脱敏

错误示例：

```go
type ExitError struct {
    CLI    string
    Args   []string
    Code   int
    Stderr string
}
```

## 9. podman 与 docker 差异

### 9.1 加载/保存

```text
podman load -i <archive>
podman save --format oci-archive -o <archive> <image>

docker load -i <archive>
docker save -o <archive> <image>
```

### 9.2 运行

```text
podman run --platform <p> --privileged --userns keep-id ...
docker run --platform <p> --privileged ...
```

说明：

- `--userns keep-id` 仅 podman
- docker 不支持时不要拼空参数
- 由实现决定是否追加

### 9.3 查询

统一用 JSON：

```text
podman inspect --format json <image>
docker inspect --format '{{json .}}' <image>
```

避免解析人类可读表格。

### 9.4 推送

```text
podman push <image>
docker push <image>
```

多架构：

```text
podman manifest create <name>
podman manifest add <name> <image>
podman manifest push <name> docker://<registry>/<name>:<tag>

docker buildx imagetools create -t <name> <image1> <image2>
```

### 9.5 构建

```text
podman build --platform <p> ...
docker buildx build --platform <p> ...
```

docker 非 buildx 不支持多平台；检测能力并报错。

## 10. 多架构策略

### 10.1 单平台构建

```bash
cnb image build --cli podman --platform linux-arm64 ...
```

由 pipeline 传入 `--platform`，host 可不同。

### 10.2 多平台 manifest

```bash
cnb image manifest \
  --name localhost/team/app:1.0 \
  --image localhost/team/app:amd64 \
  --image localhost/team/app:arm64 \
  --push
```

行为：

1. 校验所有 image 存在
2. podman 走 `manifest create/add/push`
3. docker 走 `buildx imagetools create`
4. 失败时保留原 manifest，不写入半成品

### 10.3 架构检测

```text
derived.architecture -> amd64 / arm64
container_platform  -> linux/amd64
```

不在 shell 里从 `uname` 推断；由 pipeline 变量提供。

## 11. socket 使用边界

socket 只用于：

- 等待 daemon/socket 就绪
- 查询状态
- 健康检查

不用于：

- 构建
- manifest
- push
- 多架构

等待 socket：

```go
func WaitSocket(ctx context.Context, path string, timeout time.Duration) error
```

实现只需 `os.Stat` + 轮询，不引入 SDK。

## 12. CLI 命令设计

```bash
cnb image load   --cli podman --archive <path>
cnb image save   --cli podman --image <ref> --archive <path>
cnb image run    --cli podman --image <ref> --platform linux-amd64 [...]
cnb image inspect --cli podman --image <ref>
cnb image push   --cli docker --image <ref>
cnb image manifest --cli podman --name <ref> --image <ref> [...]
```

公共参数：

```text
--cli podman|docker|auto
--platform linux-amd64|linux-arm64
--timeout 2m
--log-level
```

## 13. 与现有脚本的关系

| 现有 | 迁移后 |
|---|---|
| `docker/runtime/load.sh` | 薄 shim 调用 `cnb image load` |
| `tests/images/lib.sh` | 调用 `cnb image run` / `cnb image inspect` |
| `tests/managed.sh` | 只保留测试编排，调用 cnb |
| justfile | 继续做入口，传 `CONTAINER_CLI` |

迁移目标：

```text
shell 只做参数转发
运行时差异全部在 cnb
```

## 14. justfile 入口

```bash
CONTAINER_CLI=podman just images-test
CONTAINER_CLI=docker just images-test
PLATFORM=linux-arm64 just builder
REGISTRY=harbor.example.com/team just builder
```

justfile 不判断 podman/docker，只传递参数。

## 15. 测试

### 单元测试

- fake CLI：记录 argv，返回固定 JSON/退出码
- 断言不出现 `sh -c`
- 断言路径/镜像名作为独立参数
- 断言 podman/docker 参数差异
- 断言错误包含 argv 与 stderr

### 集成测试

```text
podman: load / run / inspect / manifest
docker: load / run / inspect / manifest
```

无 docker 时跳过并明确标记。

### 回归

- `just images-test`
- `just smart` fixture
- SOPS 全量构建
- 多架构 manifest 本地验证

## 16. 迁移步骤

1. 新增 `internal/container` 接口与 exec
2. 实现 podman load/save/inspect
3. 用 `cnb image load` 替换 `load.sh` 内部
4. 实现 docker 同能力
5. 实现 run/test，替换 `tests/images/lib.sh`
6. 实现 push
7. 实现 manifest
8. 删除重复 shell 分支
9. justfile 只保留入口

## 17. 验收

- `cnb` 不依赖 Docker/Podman SDK
- 无 `sh -c` 拼接
- podman/docker 都能执行 load/run/inspect
- 多架构 manifest 可创建并推送
- justfile 可切换 `CONTAINER_CLI`
- `just check` 通过
- SOPS 构建、上传、部署不回归

## 18. 决策

```text
默认：CLI + argv
输出：JSON
socket：只用于等待/查询
SDK：不引入
多架构：按 runtime 分支
```
