# 打包应用

> 把基于 `app_desc.yaml` 的应用打成 `s-mart.tar.gz`。
> 先分清两种方式：**项目内用 just**，**交付包内直接跑 bksmartpacker**。

## 方式对比

| 方式 | 入口 | 依赖 | 适用 |
|---|---|---|---|
| 项目内 | `just package` | 仓库 + justfile + 本仓库脚本 | 开发、CI、调试 |
| 直接使用 | `bksmartpacker` 二进制 | 只需交付包内的二进制与镜像 | 交付到其他团队 / 离线环境 |

---

## 一、项目内：just package

以下命令均在 `project/offline-paketo-bk` 下执行。

### 前置

builder 镜像已存在：

```bash
cd project/offline-paketo-bk
just builder                      # debian（默认）
just variant=distroless builder   # distroless（具名参数）
```

`just package` 不负责构建 builder，缺失会直接报错。

### 最小命令

```bash
cd project/offline-paketo-bk
just src=/path/to/app package
```

`src` 是具名参数（等同环境变量 `S_MART_SRC`），不传则用 `fixtures/single`；
`out` 同理（`S_MART_OUT`，默认 `dist/<platform>`）。

### 完整命令

```bash
cd project/offline-paketo-bk

BKS_PACKAGING_VERSION=v2 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:amd64-debian-gnu \
CNBX_PLATFORM=linux/amd64 \
BKS_CACHE_HOST_DIR=/path/to/cnb-cache \
S_MART_OUT=dist/linux-amd64-v2 \
just src=/path/to/app package
```

### 生命周期

```bash
cd project/offline-paketo-bk

# 1. 构建 builder（REGISTRY 决定 tag 前缀）
REGISTRY=harbor.example.com just builder

# 2. 用同一前缀打包
REGISTRY=harbor.example.com just src=/path/to/app package
```

绕开 `REGISTRY`，显式指定 builder：

```bash
cd project/offline-paketo-bk
BUILDER_IMAGE=harbor.example.com/offline-paketo-bk/builder:amd64-debian-gnu \
just src=/path/to/app package
```

---

## 二、直接使用 bksmartpacker

交付包内只有二进制与镜像，没有 justfile。完整步骤见
[`docs/guides/binaries/GUD-002-bksmartpacker.md`](../../../docs/guides/binaries/GUD-002-bksmartpacker.md)。

> 交付包里的 `bin/*` 与镜像归档是**按架构**给的（示例均为 amd64）。arm64 用
> `bksmartpacker-linux-arm64`（**宿主架构那一个**，不是目标架构）与
> `builder:arm64-debian-gnu`；目标平台用 `--platform linux/arm64` 指定。
>
> 只有一个平台参数：**`--platform` 是目标平台**（写进 `CNB_TARGET_OS/CNB_TARGET_ARCH`，
> 只是平台声明，不决定缓存 target）。缓存 target `linux-<arch>-<libc>` 的 `<arch>` 取自
> builder 镜像架构；产物架构由构建命令决定（Go 走 `GOARCH`/`GOOS` 交叉编译）。
> 构建容器（CNB 壳）的平台始终按 `--builder-image` 指定镜像自身的架构，
> 不受 `--platform` 影响——壳由镜像唯一确定。目标架构与壳架构不一致是合法组合
> （交叉编译），只告警不拦。

```bash
tar xzf offline-paketo-bk-1.0.0-amd64-debian.tar.gz
cd offline-paketo-bk-1.0.0-amd64-debian
sha256sum -c SHA256SUMS

# 加载 builder + runtime
./bin/cnb-linux-amd64 image load --archive images/images-amd64-debian.tar

# 打包：必须显式给 --builder-image
./bin/bksmartpacker-linux-amd64 \
  --src /path/to/app \
  --builder-image localhost/offline-paketo-bk/builder:amd64-debian-gnu \
  --packaging-version v2 \
  --dest ./s-mart.tar.gz
```

与 just 的差异：

```text
没有 REGISTRY / BUILDER_IMAGE / CNBX_PLATFORM / S_MART_OUT
builder 用 --builder-image 显式指定
输出用 --dest 显式指定
运行时、缓存等用工具级环境变量
```

---

## 三、变量归属

### just 级（只在项目内有效）

| 变量 | 作用 |
|---|---|
| `REGISTRY` | builder / runtime 的 tag 前缀 |
| `BUILDER_IMAGE` | 打包所用 builder 完整引用 |
| `CNBX_PLATFORM` | 建镜像平台，同时决定 builder/runtime tag 与输出目录 |
| `S_MART_OUT` | 输出目录，默认 `dist/<platform>` |
| `CNBX_BIN` / `BPS_BIN` | 指定 cnb / bksmartpacker 二进制 |

### 工具级（just 与直接使用都生效）

| 变量 | 作用 |
|---|---|
| `BKS_PACKAGING_VERSION` | `v1` / `v2`，默认 `v2` |
| `BKS_CACHE_HOST_DIR` | 缓存目录，挂到 `/layers/cache` |
| `BKS_RUNTIME_MODE` | `pind` / `dind` / `host-podman` / `host-docker` |
| `BKS_DOCKER_HOST_SOCK` | 宿主 socket |
| `BKS_IMAGE_EXPORT_MODE` | `layout` / `daemon` |
| `BKS_CONTAINER_NETWORK` | 构建网络 |
| `BKS_BUILDER_USER` / `BKS_BUILDER_USERNS` | builder 用户 / namespace |
| `BKS_RUNTIME_HOST_DIR` | SDK 挂载目录 |
| `BKS_MODULES` | 只构建指定模块（空格分隔） |
| `BKS_BUILD_ENV` | 额外构建环境（`KEY=VALUE` 空格分隔） |

完整工具参数见
[`docs/guides/binaries/GUD-002-bksmartpacker.md`](../../../docs/guides/binaries/GUD-002-bksmartpacker.md)。

---

## 四、场景

### v1

```bash
cd project/offline-paketo-bk
BKS_PACKAGING_VERSION=v1 just src=/path/to/app package
```

### distroless builder

```bash
cd project/offline-paketo-bk
just variant=distroless builder
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:amd64-distroless-gnu \
just src=/path/to/app package
```

### 只打部分模块

```bash
cd project/offline-paketo-bk
BKS_MODULES="default api" just src=/path/to/app package
```

部分模块包可能不独立可部署，仅用于局部验证。
