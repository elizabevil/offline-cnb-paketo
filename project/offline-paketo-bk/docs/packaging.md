# 使用 just 打包应用

## 0. 先区分两条链

### A. 构建方案镜像

一次构建，给后续所有应用打包使用：

```bash
just builder              # Debian builder
just builder distroless   # distroless builder
# runtime 由 offline-paketo 生产：
just --justfile ../offline-paketo/justfile runtime pind debian
```

产物是：

```text
localhost/offline-paketo-bk/builder:<arch>-<variant>
localhost/offline-paketo/runtime-<pind|dind>:<arch>-<variant>
```

对外交付构建方案时：

```bash
just deliver 1.0.0 debian
```

生成的是**构建方案压缩包**，不是应用 s-mart。

### B. SaaS 部署包

针对某个应用生成 s-mart：

```bash
just smart /path/to/app
```

产物是：

```text
dist/<platform>/s-mart.tar.gz
```

内部包含：

```text
应用镜像（web.tar / web.tgz）
app_desc.yaml
artifact.json
logo.png
```

`s-mart` 才是交给平台部署的包。

### 关系

```text
构建方案镜像（builder/runtime）
        ↓
bksmartpacker --src 应用目录
        ↓
s-mart 部署包
        ↓
平台上传/部署
```

## 生命周期入口

| 阶段 | 命令 | 做什么 | 是否重建镜像 |
|---|---|---|---|
| 准备 builder | `just builder` | Debian builder | 是 |
| 准备 builder | `just builder distroless` | distroless builder | 是 |
| 准备 runtime | offline-paketo 的 runtime recipe | pind/dind × debian/distroless | 是 |
| 只打包 | `just smart /path/to/app` | 生成 s-mart | **否** |

CI 常规路径：

```bash
# 镜像准备阶段
just builder

# 应用打包阶段
just smart /path/to/app
```

`just smart` 只使用已有 builder，不负责构建 builder。
builder 缺失会直接报错。

## 1. 完整命令

```bash
BKS_PACKAGING_VERSION=v2 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:amd64-debian \
BKS_PLATFORM=linux/amd64 \
REGISTRY=localhost \
CNB_CACHE_DIR=/home/debi/IdeaProjects/Learn-cnb-paketo/.cache/bk-cache-run \
S_MART_OUT=dist/linux-amd64-v2 \
just smart /path/to/app
             └────────── src
```

`src` 是 `just smart` 的**第一个位置参数**，不是 `src=...`。

## 2. 最小命令

```bash
just smart /path/to/app
#          ^^^^^^^^^^^
#          src
```

默认使用：

```text
v2 + Debian builder + 当前平台
```

## 3. 参数说明

### 3.1 just 参数

| 参数名称 | 含义 | 范围 | 描述 |
|---|---|---|---|
| `src`（第 1 个位置参数） | 应用目录 | 目录路径 | 必须包含 `app_desc.yaml`；不传则使用 `fixtures/single` |

### 3.2 环境变量

| 参数名称 | 含义 | 范围 | 描述 |
|---|---|---|---|
| `BKS_PACKAGING_VERSION` | 打包协议 | `v1` / `v2` | 默认 `v2`；v1 为每模块 tgz，v2 为构建组 + `artifact.json` |
| `BUILDER_IMAGE` | builder 镜像 | 镜像引用 | 默认 `<registry>/offline-paketo-bk/builder:<arch>-debian` |
| `BKS_PLATFORM` | 目标平台 | `linux/amd64` / `linux/arm64` | 默认宿主架构 |
| `REGISTRY` | 镜像仓库前缀 | registry 地址 | 默认 `localhost` |
| `CNB_CACHE_DIR` | 构建缓存目录 | 目录路径 | 默认 `.cache/bk-cache` |
| `S_MART_OUT` | 输出目录 | 目录路径 | 默认 `dist/<platform>`；产物固定名 `s-mart.tar.gz` |
| `BKS_MODULES` | 只构建指定模块 | 模块名，空格分隔 | 默认全部模块；部分包不可直接部署 |
| `BKS_BUILD_ENV` | 额外构建环境 | `KEY=VALUE`，空格分隔 | 传给 bksmartpacker，如镜像/代理 |
| `CNB_RUNTIMES` | SDK 挂载目录 | 目录路径 | 可选；Go/Node/Python SDK 不内置 |
| `BKS_BUILDER_USER` | builder 用户 | `uid:gid` | 默认 `1000:1000` |
| `BKS_BUILDER_USERNS` | builder userns | `keep-id` / 空 | 仅影响 podman |
| `CNB_DOCKER_SOCK` | Docker socket | socket 路径 | 默认 `/run/user/<uid>/podman/podman.sock`；dind 场景可覆盖 |
| `CNB_NETWORK` | 构建网络 | `host` / `bridge` / `none` | 默认 `host` |

## 4. 按场景选择

### v1

```bash
BKS_PACKAGING_VERSION=v1 just smart /path/to/app
```

### distroless builder

```bash
just builder distroless
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:amd64-distroless \
just smart /path/to/app
```

### arm64

```bash
BKS_PLATFORM=linux/arm64 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:arm64-debian \
just smart /path/to/app
```

### 只构建部分模块

```bash
BKS_MODULES="default api" just smart /path/to/app
```

### 带构建环境

```bash
BKS_BUILD_ENV="UV_PYTHON_INSTALL_MIRROR=file:///layers/cache/pymirror PIP_FIND_LINKS=file:///layers/cache/pkgs UV_NO_INDEX=1" \
just smart /path/to/app
```

## 5. 输出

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

## 6. 校验

```bash
script/bin/bksmartpacker-linux-amd64 --inspect <out>/s-mart.tar.gz
sha256sum <out>/s-mart.tar.gz
```
