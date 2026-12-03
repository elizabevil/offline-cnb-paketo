# executor 辅助函数边界

> 状态：**历史 / 已实施**。保留为辅助函数边界分析记录。

## 1. 问题

当前 `executor.go` 里有三个自由函数：

```go
func loadedImageName(output string) string
func hasMountTarget(mounts []string, target string) bool
func fileURL(pathname string) string
```

前两个依赖字符串约定，放在执行器里不合适：

```text
loadedImageName   从 docker/podman 人类可读输出里捞镜像名
hasMountTarget    从 --mount 原始参数里做子串匹配
fileURL           纯字符串构造
```

## 2. 推荐方案（结论）

结论：三个自由函数全部移除。

### 2.1 镜像加载

这些数据调用方本来就知道，不需要从产物反查。

不引入 `LoadResult`，也不枚举镜像。

推荐接口：

```go
Load(ctx, archive string) error
```

调用方在加载前已经持有目标引用：

```text
fake runner       → fakeRunnerImage(platform)
自定义 run image  → BKS_RUN_IMAGE
构建输出          → step.OutputImage()
```

规则：

```text
1. 调用方必须提供目标引用
2. Load 只负责加载 archive
3. 需要确认时只 inspect 目标引用，不扫描全部镜像
4. 目标引用缺失时直接失败
```

`docker load` 可能给镜像加 `localhost/` 前缀，处理方式是显式 tag：

```text
expected := fakeRunnerImage(platform)
Load(archive)
Tag(expected, expected)
```

或由后端实现 `LoadAs(archive, expected)`。

不解析：

```text
docker/podman stdout
archive 内的 ref
加载前后 image 列表
```

如果 archive 来自外部且没有目标引用，属于调用方输入不完整，直接报错。

### 2.2 挂载参数

推荐在 config 边界解析一次：

```go
type Config struct {
    ExtraMounts []container.Mount
}
```

检查：

```go
hasMountTarget(mounts []container.Mount, target string) bool
```

规则：

```text
target 精确匹配
invalid mount 直接报错
不再 strings.Contains 原始参数
```

### 2.3 文件 URL

推荐移到 workspace：

```go
func (w *Workspace) SourceURL() string
```

executor 不再知道 `file://` 编码。

### 2.4 最终边界

```text
executor       只编排动作
container      负责 load/inspect/mount 的结构化结果
config         负责把环境变量解析成结构
workspace      负责路径到 URL
```

删除：

```text
loadedImageName
hasMountTarget 的字符串实现
fileURL
```

## 3. loadedImageName

### 当前实现

```text
image load -i archive
  ↓ stdout
"Loaded image: xxx"
  ↓
loadedImageName 逐行找前缀
```

### 为什么不行

```text
输出不是 API
Docker / Podman 文案不同
不同版本可能变化
可能有 localhost/ 前缀
可能一次加载多个镜像
可能只输出 ID
```

`Loaded image:` 是英文文案，不是稳定协议。

### 可选方案

#### A. 使用已知目标名

fake runner 创建时已知 tag：

```text
cnb-fake-runner:<platform>
```

加载后直接 `image inspect <tag>`，存在即用；不存在则失败。

适合 fake runner，不适用于任意 run image archive。

#### B. 加载前后对比 image ID

```text
before = image ls --format {{.ID}}
load archive
after  = image ls --format {{.ID}}
newID  = after - before
```

优点：

- 不解析人类输出
- Docker / Podman 都支持

缺点：

- 并发构建时可能拿到别的镜像
- 需要锁或构建级隔离
- 每次全量枚举 image，CI 镜像多时性能差

#### C. 从 archive 读取 reference

OCI archive 有 `index.json` / manifest，可能带 `org.opencontainers.image.ref.name`。

```text
archive index
  ↓
reference / digest
  ↓
image inspect <reference|digest>
```

优点：不依赖 load 输出  
缺点：docker-archive 与 oci-archive 格式不同，需要统一抽象

#### D. 扩展 container 接口

```go
LoadAs(ctx, archive, reference string) error
```

实现层负责：

- 加载 archive
- 确保镜像最终有指定 reference
- 不返回镜像列表

这是推荐实现，调用方已有引用。

### 推荐

分阶段：

```text
fake runner：A，使用已知 tag
任意 run image：C，从 archive 读 reference
无法得到 reference：失败，不回退到 stdout 解析
```

不要保留 `loadedImageName`。

## 4. hasMountTarget

### 当前实现

```go
strings.Contains(mount, "target="+target)
```

### 为什么不行

```text
target=/layers/cache-extra 会误命中 target=/layers/cache
source 路径里也可能出现 target=
--mount 参数格式可能变化
- v 与 --mount 语法不同
```

### 可选方案

#### A. 配置解析时结构化

`BKS_CONTAINER_MOUNTS` 在 config 层解析为：

```go
type Mount struct {
    Type     string
    Source   string
    Target   string
    ReadOnly bool
}
```

检查：

```go
hasMountTarget([]container.Mount, target)
```

这样执行器不再看原始字符串。

#### B. 保留 raw + parsed 两份

```go
type Config struct {
    ExtraMountsRaw    []string
    ExtraMountsParsed []Mount
}
```

优点：`RunOptions.ExtraArgs` 仍能原样传递  
缺点：两份状态需要同步

#### C. 只支持结构化 mount

`BKS_CONTAINER_MOUNTS` 改为 JSON / TOML 列表，不再接受原始 `--mount` 字符串。

最干净，但破坏现有 CLI 用法。

### 推荐

```text
配置边界解析一次
执行器只接收 []Mount
raw 参数只在最终组装 argv 时生成
```

如果必须保留 raw，解析失败直接报错，不做字符串兜底。

## 5. fileURL

### 当前实现

```go
u := &url.URL{Scheme: "file", Path: pathname}
return u.String()
```

### 评价

这个函数本身没有 I/O，也不解析外部输出，问题不大。

但放在 executor 里不合适：

```text
executor 不应该关心 URL 编码
workspace 路径转换属于 workspace/url 工具
```

建议：

```text
internal/urlutil.File(path)
```

或：

```text
workspace.SourceURL()
```

不要让 executor 直接拼 URL。

## 6. 目标边界

```text
executor
  → 只编排容器动作
  → 不解析人类输出
  → 不扫描原始 mount 字符串

container
  → 提供 LoadAs 与结构化 Mount
  → 封装 Docker/Podman 差异

config
  → 把 raw 输入解析为结构
```

## 7. 实施顺序

1. 新增 `container.LoadAs(archive, reference)`
2. 替换 `loadedImageName`
3. `BKS_CONTAINER_MOUNTS` 解析为 `[]Mount`
4. 替换 `hasMountTarget`
5. `fileURL` 移到 workspace/urlutil
6. 删除三个自由函数

## 8. 验收

```text
go test ./...
just check
```

并增加：

```text
docker load 输出变化不影响构建
--mount target 前缀不误判
OCI archive 无 reference 时明确报错
```

## 9. 非目标

- 不改变 Docker/Podman CLI 兼容范围
- 不引入容器 SDK
- 不改变 bksmartpacker 对外参数


## 10. 实施结果

```text
loadedImageName        已删除
fileURL                已删除，改用 Workspace.SourceURL
hasMountTarget         改为 []container.Mount 精确匹配
LoadAs                 已加入 container 接口
ParseMountArgs         已加入 container 包
```
