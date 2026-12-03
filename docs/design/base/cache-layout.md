# 构建缓存布局

> 状态：当前实现。

## 1. 目标

统一回答：

- 哪些缓存可以跨架构共用
- 哪些必须按目标平台隔离
- QEMU 构建如何复用缓存
- 目录结构和清理职责

## 2. 核心原则

缓存键按**目标平台**，不按宿主架构：

```text
target = <os>-<arch>-<libc>
```

当前/近期：

```text
linux-amd64-gnu
linux-arm64-gnu
```

即使暂时只有 glibc，也提前保留 libc 维度，避免后续引入 musl 时整体迁移。

规则：

```text
QEMU 不进入缓存键
宿主架构不进入缓存键
builder 架构不进入缓存键
```

原因：

```text
amd64 + QEMU 构建 arm64
和
原生 arm64 构建 arm64
```

共用同一份 arm64 缓存。

## 3. 三类缓存

### A. 可跨架构共用

| 内容 | 原因 |
|---|---|
| 下载归档 | 按 sha256 内容寻址 |
| Go module cache | 源码模块与架构无关 |
| Go build cache | Go 自身按构建参数区分，可共用 |
| checksum / metadata | 纯元数据 |
| buildpack 源码 | 脚本与配置 |

### B. 必须按 target 隔离

| 内容 | 原因 |
|---|---|
| Go SDK | go 二进制分架构 |
| Node 运行时 | node 二进制分架构 |
| Python 解释器 | 解释器分架构 |
| npm tarball | 求稳，按 target 隔离 |
| 原生 node_modules | `.node` 原生模块 |
| Python 二进制 wheel | manylinux 架构相关 |
| 应用构建层 | 产物本身是目标架构 |

### C. 不维护

本项目直接使用预编译的 `cnb` / `bksmartpacker` 二进制，不维护宿主侧编译缓存。

以下内容不属于 `BKS_CACHE_HOST_DIR`：

```text
cnb 编译缓存
gomod 工具依赖
podman 镜像缓存
builder 镜像
```

这些由开发环境或容器运行时负责。

## 4. 建议目录

推荐采用“作用域优先、target 次之”的混合布局：

```text
$BKS_CACHE_HOST_DIR/
├── shared/
│   ├── downloads/
│   │   └── <sha256>
│   ├── gomod/
│   └── gocache/
│
├── targets/
│   ├── linux-amd64-gnu/
│   │   ├── go/sdk/<version>/
│   │   ├── node/<version>/
│   │   ├── npm/<source-id>/
│   │   ├── pymirror/<source-id>/
│   │   └── python/<version>/
│   │
│   ├── linux-arm64-gnu/
│   ├── linux-amd64-musl/
│   └── linux-arm64-musl/
```

说明：

- `shared/` 跨 target 共用，内容寻址或工具自身并发安全
- `targets/` 按 target 共享的工具链与包缓存
- 不设 `projects/`
- 不设 `builds/`；单次构建临时状态放 workspace

不采用 target 作为第一层，因为 shared 和 target 的清理边界会混在一起。

## 4.1 为什么不是纯 target-first

纯 target-first：

```text
linux-amd64-gnu/
  go/sdk/
  node/
  python/
```

问题：

- 全局 shared 内容没有独立位置
- target 目录同时承担工具链和共享内容
- 后续新增 arch/libc 时根目录膨胀

混合布局更接近常见构建缓存的分层：

```text
共享内容
  ↓
共享工具链（按 target）
```

## 4.1.1 不设 projects，也不设 tenant scope

之前把 `projects/<app>` 当作“应用相关缓存”，这个划分不准确。

例如私有 pymirror：

```text
两个 Python 应用使用同一个私有源
包版本相同
```

它们可以共用同一份 pymirror，不需要按应用隔离。

npm tarball、Go module、uv cache 同理：

```text
缓存键是包坐标 + 来源 + target
不是应用名
```

所以推荐：

```text
shared     内容寻址 / 跨 target
targets    工具链 / 包缓存，按 target
```

## 4.1.2 按来源区分，不按账号

不需要 tenant/registry scope。

规则：

```text
同一个来源 → 共用
不同来源   → 按来源区分
```

来源包括：

```text
registry URL
镜像站 URL
包坐标 + 版本
归档 sha256
```

示例：

```text
targets/linux-amd64-gnu/pymirror/<source-id>/
targets/linux-amd64-gnu/npm/<source-id>/
```

`source-id` 是规范化来源地址的哈希：

```text
sha256("https://pypi.example.com/simple")[:12]
```

不是账号，不是租户。

本地 wheel 不使用 URL source-id，而使用内容 hash：

```text
pymirror/local-<hash>/
```

方案见 [python-wheel-cache.md](../../proposals/python-wheel-cache.md)。

两个账号只要有相同权限，就共享同一份缓存。

### 凭据不进入缓存

缓存目录只存：

```text
包内容
包索引
校验和
```

不存：

```text
token
账号
密码
```

凭据在构建时通过环境变量或 secret 注入，不写缓存。

### 什么时候才按来源区分

```text
同名包来自不同 registry
私有源和公共源混用
镜像站内容不一致
```

这时按来源分开，避免内容混淆。

## 4.2 业界参考

没有统一的“CNB 缓存目录标准”，常见做法分三类：

- BuildKit：内容寻址的共享缓存，不按项目分层
- Bazel：内容寻址 action cache，输出目录按 workspace 隔离
- GitHub Actions：cache key 通常包含 OS / arch / 工具版本，scope-first

Paketo/CNB 的文件缓存由 buildpack 自己决定，`/layers/cache` 只是挂载点，没有跨 buildpack 的目录规范。

因此推荐：

```text
shared     跨 target、内容寻址
targets    按 target 共享的工具链与包缓存
```

这不是某一家规范，而是把“共享内容 / 共享工具链 / 构建临时状态”分开。

## 5. Buildpack 映射

### Go

| 路径 | 归属 |
|---|---|
| `shared/downloads/<sha256>` | 共用 |
| `shared/gomod` | 共用 |
| `shared/gocache` | 共用 |
| `targets/linux-<arch>-<libc>/go/sdk/<version>` | target |

`GOMODCACHE`、`GOCACHE` 共用。
`GOROOT` 按 target。

### Node

| 路径 | 归属 |
|---|---|
| `targets/linux-<arch>-<libc>/npm` | target |
| `targets/linux-<arch>-<libc>/node/<version>` | target |
| 应用内 `node_modules` | target |

### Python

| 路径 | 归属 |
|---|---|
| `targets/linux-<arch>-<libc>/python/install/<version>` | target |
| `targets/linux-<arch>-<libc>/python/uv` | target，uv 自己管理 |
| `targets/linux-<arch>-<libc>/pymirror/local-<hash>` | target，本地分发文件（当前实现） |

`UV_CACHE_DIR` 指向 `python/uv`，内部结构由 uv 管理：

```text
下载内容
索引元数据
sdist 构建产物
wheel 缓存
解析结果
```

本项目只创建目录，不解析 uv cache，也不再维护第二套 pip 缓存（`http-v2` / `wheels`）。

`pymirror/local-<hash>` 由 bksmartpacker 写入，结构为：

```text
local-<hash>/
├── <wheel>.whl          # 平铺，不按 tag 分类（uv 自行筛选）
├── <sdist>.tar.gz
├── .layout              # 布局标识，当前为 flat
└── .manifest            # 文件名:大小
```

`hash = sha256(排序后的「文件名:内容 sha256」)[:12]`：只依赖文件名与内容，
同一批文件换个源目录布局仍命中同一目录。`.layout` 或 `.manifest` 不一致、
文件缺失或大小不符时整目录重建。清理由使用方负责，见第 9 节。

Python wheel 的完整方案见
[python-wheel-cache.md](../../proposals/python-wheel-cache.md)。

## 5.1 libc / variant 的区分

目标键从设计开始就包含 libc：

```text
linux-amd64-gnu
linux-arm64-gnu
linux-amd64-musl
linux-arm64-musl
```

当前实际只构建 `gnu`，但目录和键预留 `musl`。

`debian` / `distroless` 仍然是镜像打包变体：

```text
两者都是 Debian / glibc
共用 linux-<arch>-gnu 缓存
```

它们不是独立 libc，不进入 target 键。

### 在哪里识别

平台：

```text
pipeline.toml
  spec.project.platform = linux-amd64 | linux-arm64
```

builder 变体：

```text
just builder debian
just builder distroless
```

它决定：

```text
builder 镜像
runtime 镜像
```

不进入缓存键。

生命周期传入：

```text
CNB_TARGET_ARCH
```

Go buildpack 用它选择 SDK。

### 未来加入 musl 时

如果出现 Alpine / musl：

```text
linux-amd64-gnu
linux-amd64-musl
```

缓存必须分开，因为依赖不同：

| 依赖 | glibc | musl |
|---|---|---|
| Node 原生模块 | glibc 构建 | musl 构建 |
| Python wheel | manylinux | musllinux |
| Go CGO | glibc 工具链 | musl 工具链 |

不能共用 target 缓存。

当前只构建 `gnu`；`musl` 目录和键预留，暂不实现。

### variant 与 libc 独立

不能把 variant 直接映射成 libc：

```text
distroless 可以是 gnu
distroless 也可以承载 musl 产物
alpine 只是常见 musl 基础镜像
```

因此拆成两个维度：

```text
variant = 基础镜像/打包形态
libc    = gnu | musl
```

builder tag 建议：

```text
builder:<arch>-<variant>-<libc>
```

示例：

```text
builder:amd64-debian-gnu
builder:amd64-distroless-gnu
builder:amd64-distroless-musl
builder:amd64-alpine-musl
```

缓存 target 只使用 libc：

```text
linux-amd64-gnu
linux-amd64-musl
linux-arm64-gnu
linux-arm64-musl
```

variant 不进入缓存键。

pipeline 显式声明 libc：

```toml
[spec.project]
libc = "gnu" # gnu | musl
```

不靠 variant 名推断。

官方 Paketo builder 当前只有 Ubuntu / UBI（glibc），没有官方 Alpine/musl builder，因此这部分命名需要自定义。

### npm tarball 评估

npm 的 `_cacache` 存放的是包 tarball，内容按完整性哈希寻址，理论上可以跨架构共用。

但存在平台差异：

- `optionalDependencies` 带 `os` / `cpu` / `libc`
- 包内可能包含多平台预编译文件
- 私有 registry 的 tarball 不保证跨平台一致
- 缓存命中不代表安装结果可复用

结论：

```text
共享 tarball 不会直接损坏安装结果
但会增加“以为命中、实际还要下载”的情况
```

考虑到 npm 缓存通常不是主要瓶颈，维持按 target 隔离，求稳。


## 6. QEMU 规则

### amd64 宿主构建 arm64

```text
target = linux-arm64-gnu
builder = arm64
QEMU = 开启
```

写入：

```text
targets/linux-arm64-gnu/go/sdk/<version>
```

### 原生 arm64 构建 arm64

```text
target = linux-arm64-gnu
builder = arm64
QEMU = 不需要
```

复用同一目录。

### amd64 交叉编译 arm64

```text
target = linux-arm64-gnu
builder = amd64
QEMU = 不需要
```

Go 场景：

```text
targets/linux-amd64-gnu/go/sdk/<version>
GOOS=linux GOARCH=arm64
```

不使用 `linux-arm64-gnu/go/sdk`，因为 amd64 builder 不能执行 arm64 `go`。

## 7. 一致性要求

### 原子写入

SDK / 运行时解压先写临时目录，再原子 rename：

```text
sdk/.tmp-<random>/
  ↓
sdk/<version>/
```

不能直接解压到最终路径。

`pymirror/local-<hash>` 目前仍是就地重建（先删目录再逐文件写入），尚未改成本节的
临时目录 + 原子 rename；在此之前依赖 `.manifest` 在下一次构建时自愈。

### 完整性 marker

每个缓存目录都要有判断「内容完整、且与当前请求匹配」的依据，形式随目录而定：

```text
pymirror/local-<hash>   .layout（布局）+ .manifest（文件名:大小）
物料 bundle             binaries/.meta/<id>@<version>.sha256
python/install/<ver>    目录名即版本，命中前用 sys.version_info 校验
```

只有标记与内容校验都通过才算命中。

### 并发

与 `docs/proposals/run-image-and-pind.md` §18.6 的结论一致：

```text
Go build cache / module cache：Go 自身有锁与原子写，不加外层锁
uv cache：uv 自身有锁与原子写
npm cache：cacache 内容寻址，通常安全
```

这些不需要我们额外加全局锁。

需要区分的是我们自己的可变目录：

```text
Go SDK 解压目录
runtime 解压目录
buildpack 自管缓存
```

规则：

```text
写临时目录
原子 rename
完成后写 .complete
```

缓存范围仍按之前结论分层：

```text
shared/           只读或内容寻址
targets/<target>/ 工具链与包缓存
```

不要默认把整个 `/layers/cache` 当成全局可写。

### 权限

builder 用户与缓存目录 UID 必须匹配。

rootless / keep-id 场景需要明确：

```text
cache owner
builder uid:gid
```

## 8. Fake runner

managed runtime 的 fake runner 镜像只生成一次：

```text
tag = <fake-runner-base>:<target>
```

规则：

```text
镜像已存在 → 直接复用
不存在 → 创建一次
```

避免每次构建都 `image import` 出新的 `<none>` 镜像。

导出 archive 可以按构建执行，但不再重复生成镜像。

## 9. 清理策略

清理由缓存使用方负责，不由构建工具负责。

本项目不提供：

```text
自动 prune
LRU
TTL
按大小清理
```

理由：

- CI 缓存生命周期由 CI 平台管理
- 本地缓存由开发者管理
- 工具方无法知道多个项目、多个 target 的共享情况

与 `docs/design/runtime/cache.md` 的结论一致：

```text
本阶段不做自动 prune
```

清理建议由使用方按 target 整个目录删除：

```text
删除 linux-arm64-gnu/
不影响 linux-amd64-gnu/
```

## 9.1 BKS_CACHE_HOST_DIR 默认值

只保留一个规范默认值：

```text
<repo>/.cache/cnb-cache
```

just 打包、测试、手工调用都使用它。

测试需要隔离时可以显式覆盖，但不再维护第二个默认目录：

```text
BKS_CACHE_HOST_DIR=/tmp/cnb-cache-<case>
```

直接调用 bksmartpacker 时，显式设置 `BKS_CACHE_HOST_DIR` 才挂载缓存；不设置就不复用缓存，不强制默认回退。

旧的 BK 专用默认不再使用：

```text
.cache/bk-cache
.cache/bk-cache-run
```

## 9.1.1 缓存与挂载

`BKS_CACHE_HOST_DIR` 不是独立机制，它是容器挂载的语法糖：

```text
BKS_CACHE_HOST_DIR=/repo/.cache/cnb-cache
  ≡
--mount type=bind,source=/repo/.cache/cnb-cache,target=/layers/cache
```

因此只有两个输入：

```text
BKS_CACHE_HOST_DIR       宿主缓存根目录（展开为 cache mount）
BKS_CONTAINER_MOUNTS     通用容器挂载参数
```

派生值：

```text
CNB_CACHE_DIR=/layers/cache
```

`CNB_CACHE_DIR` 是 CNB/buildpack 看到的容器内路径，不是宿主路径。

合并规则：

```text
1. BKS_CACHE_HOST_DIR 展开为 cache mount
2. 合并 BKS_CONTAINER_MOUNTS
3. 同 target 时，显式 BKS_CONTAINER_MOUNTS 优先
```

生命周期：

| 变量 | 生命周期 |
|---|---|
| `BKS_CACHE_HOST_DIR` | 跨构建持久 |
| `BKS_CONTAINER_MOUNTS` | 单次调用 |
| `CNB_CACHE_DIR` | 单次 builder 容器 |

## 9.2 容器内挂载点

所有目标共用同一个挂载点：

```text
host:      <repo>/.cache/cnb-cache
container: /layers/cache
```

不会因为固定 `/layers/cache` 产生冲突，前提是 buildpack 只写：

```text
/layers/cache/shared/...
/layers/cache/targets/linux-<arch>-<libc>/...
```

不能写：

```text
/layers/cache/go
/layers/cache/node
/layers/cache/python
```

否则多个 target 会冲突。

并发规则：

- 不同 target 目录互不冲突
- 相同 target 需要文件锁
- shared 下载目录需要内容锁

## 10. 兼容性

直接采用新布局，不兼容旧路径。

旧路径：

```text
go/sdk/go<version>
target-less go/build/
node/<version>/
python/<version>/
```

不再读取，直接删除或忽略。

不提供迁移脚本、不建软链接。

## 11. 已确认

1. target 键为 `<os>-<arch>-<libc>`
2. builder tag 为 `<arch>-<variant>-<libc>`
3. pipeline 使用 `[spec.project] libc`
4. 默认 `BKS_CACHE_HOST_DIR=<repo>/.cache/cnb-cache`
5. 布局为 `shared/` + `targets/`
6. 包缓存按 source-id 区分，不按账号/tenant
7. npm tarball 按 target 隔离
8. 不保留 build 级缓存，构建临时状态放 workspace

## 11.1 实现状态

已实现：

1. target key 解析（含 libc）
2. builder 注入 `CNB_TARGET_LIBC`
3. Go SDK / Node / Python 缓存落到 `targets/`
4. Go module / build cache 落到 `shared/`
5. builder tag 使用 `<arch>-<variant>-<libc>`
6. just / 测试默认缓存统一为 `.cache/cnb-cache`
7. `pymirror/local-<hash>` 扁平布局与清单校验，见第 5 节

未覆盖：

- 旧缓存目录由使用方手动清理，工具不处理

## 12. 非目标

- 不改变 buildpack 版本解析
- 不改变 pipeline 语义
- 不引入新的外部缓存服务
- 不改变 builder 镜像内容
- 不实现缓存清理
- 不做旧路径迁移
