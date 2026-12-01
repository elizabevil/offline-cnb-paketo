# 使用 just 打包应用

> 只讲「用 `just package` 把应用打成 s-mart」。
> 构建方案镜像与交付包见 [architecture](../../../docs/design/base/architecture.md) 与
> [bk-build-delivery](../../../docs/guides/bk-build-delivery.md)。
> 以下命令均在 `project/offline-paketo-bk` 目录下执行。

## 前置

builder 镜像已存在：

```bash
cd project/offline-paketo-bk
just builder              # debian
just builder distroless   # distroless
```

`just package` 不负责构建 builder，缺失会直接报错。

## 完整命令

```bash
BKS_PACKAGING_VERSION=v2 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:amd64-debian \
BKS_PLATFORM=linux/amd64 \
CNB_CACHE_DIR=/path/to/bk-cache-run \
S_MART_OUT=dist/linux-amd64-v2 \
just package /path/to/app
             └────────── src
```

`src` 是 `just package` 的第一个位置参数，不是 `src=...`。

## 生命周期命令

### 1. 构建 builder 镜像

```bash
cd project/offline-paketo-bk
REGISTRY=harbor.example.com just builder
# 产出 → harbor.example.com/offline-paketo-bk/builder:amd64-debian
```

### 2. 打包应用

用构建出的 builder：

```bash
cd project/offline-paketo-bk
BUILDER_IMAGE=harbor.example.com/offline-paketo-bk/builder:amd64-debian \
just package /path/to/app
```

### 3. 完整流程

```bash
cd project/offline-paketo-bk

# 第一步：构建 builder（REGISTRY 决定 tag 前缀）
REGISTRY=harbor.example.com just builder

# 第二步：同一前缀打包（默认 BUILDER_IMAGE 生效）
REGISTRY=harbor.example.com just package /path/to/app
```

绕开 `REGISTRY`，显式指定 builder：

```bash
cd project/offline-paketo-bk
BUILDER_IMAGE=harbor.example.com/offline-paketo-bk/builder:amd64-debian \
just package /path/to/app
```

## 最小命令

```bash
just package /path/to/app
```

默认：

```text
v2 + Debian builder + 当前平台
```

## 参数

### just 参数

| 参数 | 含义 | 功能描述 |
|---|---|---|---|
| `src`（第 1 个位置参数） | 应用目录 | 目录路径 | 含 `app_desc.yaml`；不传用 `fixtures/single` |

### 环境变量（按作用命令区分）

| 变量 | 作用命令 | 含义 | 功能描述 |
|---|---|---|---|
| `REGISTRY` | `builder` / `deliver` / `runtime` | 镜像 tag 前缀 | registry 地址，默认 `localhost`；只决定镜像名的前缀，不决定打包用哪个 builder |
| `BKS_PLATFORM` | `builder` / `smart` | 目标平台 | `linux/amd64`（默认）或 `linux/arm64`；同时决定输出目录、builder tag 与 `artifact.json` 架构 |
| `BUILDER_IMAGE` | `smart` | builder 镜像（完整引用） | 显式覆盖打包所用的 builder；默认 `<registry>/offline-paketo-bk/builder:<arch>-debian` |
| `BKS_PACKAGING_VERSION` | `smart` | 打包协议 | `v1`（每模块一个 `.tgz`）或 `v2`（构建组 + 自动生成 `artifact.json`），默认 `v2` |
| `CNB_CACHE_DIR` | `smart` | 缓存目录 | 宿主机持久缓存目录，挂到容器 `/layers/cache`；默认 `.cache/bk-cache` |
| `S_MART_OUT` | `smart` | 输出目录 | 产物目录，默认 `dist/<platform>`；产物固定名 `s-mart.tar.gz` |
| `BKS_MODULES` | `smart` | 只构建指定模块 | 值为 `app_desc.yaml` 中 `modules[].name`，空格分隔；默认全部模块。部分模块包可能不独立可部署，仅用于局部验证 |
| `BKS_BUILD_ENV` | `smart` | 额外构建环境 | `KEY=VALUE` 空格分隔，传给 bksmartpacker 构建容器；用于镜像/代理/离线源，例如 `PIP_FIND_LINKS=... UV_NO_INDEX=1` |
| `CNB_RUNTIMES` | `smart` | SDK 挂载目录 | 预置 Go/Node/Python SDK 的宿主机目录，挂到 `/cnb/runtimes`；不传则由 buildpack 下载或走缓存 |
| `BKS_BUILDER_USER` | `smart` | builder 容器用户 | `uid:gid`，默认 `1000:1000`（非 root） |
| `BKS_BUILDER_USERNS` | `smart` | builder 用户命名空间 | `keep-id`（把宿主机 uid 映射进容器）或空（不做映射）；仅 podman 生效 |
| `CNB_DOCKER_SOCK` | `smart` | Docker socket | 默认 `${XDG_RUNTIME_DIR}/podman/podman.sock`；dind 场景指向 inner docker socket |
| `CNB_NETWORK` | `smart` | 构建网络 | `host`（默认，直连宿主网络）/ `bridge`（隔离网络）/ `none`（完全无网络，配合离线物料） |

## 场景

### v1

```bash
BKS_PACKAGING_VERSION=v1 just package /path/to/app
```

### distroless builder

```bash
just builder distroless
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:amd64-distroless \
just package /path/to/app
```

### arm64

```bash
BKS_PLATFORM=linux/arm64 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:arm64-debian \
just package /path/to/app
```

### 指定模块

```bash
BKS_MODULES="default api" just package /path/to/app
```

### 离线依赖

```bash
BKS_BUILD_ENV="PIP_FIND_LINKS=file:///layers/cache/pkgs UV_HTTP_TIMEOUT=600" \
just package /path/to/app
```

## 输出

```text
<out>/s-mart.tar.gz
<out>/s-mart.tar.gz.sha256
```

v1：

```text
.Version
app_desc.yaml
logo.png
artifact.json      # 源码存在时复制
<module>.tgz
```

v2：

```text
.Version
app_desc.yaml
logo.png
artifact.json      # 自动生成
<group>.tar
```

## 校验

```bash
script/bin/bksmartpacker-linux-amd64 --inspect <out>/s-mart.tar.gz
sha256sum <out>/s-mart.tar.gz
```
