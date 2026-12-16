# offline-paketo-bk 测试

> 默认非 root builder。构建产物与校验和落在 `.cache/tests/`，不入库。

## 1. 完整命令

### 1.1 just 入口（推荐）

签名：recipe 不接位置参数，全部是「具名参数（写在 recipe 名之前）+ 环境变量兜底」。
规则见 [PRT-003-subproject-contract.md](../../../docs/design/base/protocol/PRT-003-subproject-contract.md) §一·五。

| 具名参数 | 环境变量 | 取值 | 含义 |
|---|---|---|---|
| `component` | `BKS_COMPONENT` | `pind` / `dind` | runtime 组件 |
| `runtime_variant` | `BKS_RUNTIME_VARIANT` | `debian` / `distroless` | 运行时变体 |
| `variant` | `BKS_BUILDER_VARIANT` | `debian` / `distroless` | builder 变体 |
| `export_mode` | `BKS_TEST_EXPORT` | `layout` / `daemon` | 导出模式 |
| `app` | `BKS_APP` | 目录 | 应用目录，默认 `fixtures/single` |
| `platform` | `CNBX_PLATFORM`（其次 `PLATFORM`） | 宿主架构 | 目标平台 `linux-amd64` / `linux-arm64` |

示例：

```bash
just test-runtime
# component=pind   runtime=debian   builder=debian   export=layout

just component=dind runtime_variant=distroless export_mode=daemon test-runtime
# component=dind   runtime=distroless   builder=debian   export=daemon

BKS_COMPONENT=dind BKS_TEST_EXPORT=daemon just test-runtime
# 环境变量兜底，等效
```

### 1.2 直接调用脚本

```bash
BKS_TEST_MODE=dind \
BKS_RUNTIME_VARIANT=debian \
BKS_BUILDER_VARIANT=debian \
BKS_TEST_EXPORT=layout \
BKS_APP=project/offline-paketo-bk/fixtures/single \
CNBX_PLATFORM=linux-amd64 \
project/offline-paketo-bk/tests/managed.sh
```

> 平台默认取宿主架构；`PLATFORM=linux-arm64` 与 `CNBX_PLATFORM=linux-arm64`（或 `linux/arm64`）等价，
> 矩阵、`managed.sh`、`variants.sh`、`quick.sh`、`export-modes.sh` 都认。

### 1.3 变体矩阵

```bash
just test-runtime-variants
```

默认覆盖：

```text
builder: debian + distroless
runtime: pind/dind × debian/distroless
```

可缩小范围：

```bash
BKS_COMPONENTS=pind \
BKS_RUNTIME_VARIANTS=distroless \
BKS_BUILDER_VARIANTS=distroless \
  just test-runtime-variants
```

### 1.4 其他入口

```bash
just test-quick
just test-export-modes
just test-runtime-variants
```

## 2. 参数

### 2.1 just 参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `app` | `fixtures/single` | 应用目录，需含 `app_desc.yaml` |
| `platform` | 宿主架构 | `linux-amd64` 或 `linux-arm64` |

### 2.2 环境变量（脚本）

| 变量 | 默认 | 说明 |
|---|---|---|
| `BKS_APP` | `fixtures/single` | 应用目录 |
| `CNBX_PLATFORM`（其次 `PLATFORM`） | 宿主架构 | 目标平台 |
| `BKS_TEST_MODE` | `pind` | `pind` 或 `dind` |
| `BKS_RUNTIME_VARIANT` | `debian` | `debian` 或 `distroless` |
| `BKS_BUILDER_VARIANT` | `debian` | 单次使用的 builder 变体（`debian` \| `distroless`） |
| `BKS_BUILDER_LIBC` | `gnu` | builder 镜像 tag 的 libc 段 |
| `BKS_BUILDER_VARIANTS` | `debian distroless` | 矩阵 builder 变体 |
| `BKS_RUNTIME_VARIANTS` | `debian distroless` | 矩阵 runtime 变体 |
| `BKS_COMPONENTS` | `pind dind` | 矩阵 runtime 组件 |
| `BKS_TEST_EXPORT` | `layout` | `layout` 或 `daemon` |
| `BKS_CACHE_HOST_DIR` | `.cache/project/offline-paketo-bk/cache` | 跨构建缓存目录 |
| `BPS_BIN` | `script/bin/bksmartpacker-linux-amd64` | bksmartpacker 二进制 |
| `BKS_INNER_CONTAINER_CLI` | `/tmp/dockerbin/docker` | 仅 dind 使用，inner Docker CLI |
| `BKS_BUILDER_USER` | `1000:1000` | builder 用户 |
| `BKS_BUILDER_USERNS` | `keep-id` | builder userns |

## 3. 前置条件

- 目标 runtime 镜像已加载：

```bash
podman image exists localhost/offline-paketo/runtime-pind:amd64-debian
podman image exists localhost/offline-paketo/runtime-pind:amd64-distroless
podman image exists localhost/offline-paketo/runtime-dind:amd64-debian
podman image exists localhost/offline-paketo/runtime-dind:amd64-distroless
```

- builder 镜像已存在（先执行 `just builder`）。
- dind 需要 inner Docker CLI 在 `/tmp/dockerbin/docker`（或通过 `BKS_INNER_CONTAINER_CLI` 指定）。

## 4. 脚本

| 文件 | 用途 |
|---|---|
| `quick.sh` | host-podman 快速验证 |
| `managed.sh` | pind/dind 非 root 验证 |
| `export-modes.sh` | host layout/daemon 对比 |

`managed.sh` 用 `/tmp/cnb-managed-*` 短路径作 workspace：Unix socket 路径超过
108 字符会连接失败。

## 5. 产物

```text
.cache/tests/offline-paketo-bk/<platform>/s-mart-<runtime>-<export>-<arch>.tar.gz
```

例：

```text
.cache/tests/offline-paketo-bk/linux-amd64/s-mart-dind-layout-amd64.tar.gz
```

## 6. 历史

原 `run-test.sh` 已迁移为 `quick.sh`。
