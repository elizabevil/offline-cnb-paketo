# 参数与环境变量管理

> 状态：**当前实现**。

## 1. 规则

```text
1. CLI 是唯一事实来源；环境变量只作为默认值
2. 优先级：CLI > 环境变量 > 配置文件 > 内置默认
3. 命名：<OWNER>_<SCOPE>_<ROLE>
4. 宿主路径带 HOST，容器路径带 CONTAINER 或使用 CNB_ 协议名
5. 不保留旧名别名
6. 变量名统一使用 env.Key 类型别名
7. 常量按功能分组，不集中成单个大 const 块
```

角色：

```text
MODE              模式
IMAGE             镜像名
HOST_DIR          宿主目录
HOST_FILE         宿主文件
HOST_SOCK         宿主 socket
CONTAINER_*       容器内路径或参数
```

## 2. bksmartpacker 变量

| 变量 | 作用 |
|---|---|
| `BKS_RUNTIME_MODE` | 运行时模式：`host-podman` / `host-docker` / `pind` / `dind` |
| `BKS_RUNTIME_DRIVER` | 运行时驱动：`host` / `managed` |
| `BKS_CONTAINER_CLI` | outer runtime CLI |
| `BKS_INNER_CONTAINER_CLI` | inner runtime CLI |
| `BKS_BUILDER_USER` | builder 用户 |
| `BKS_BUILDER_USERNS` | builder userns |
| `BKS_DOCKER_HOST_SOCK` | 宿主 Docker/Podman socket |
| `BKS_IMAGE_EXPORT_MODE` | 应用镜像导出：`layout` / `daemon` |
| `BKS_CONTAINER_NETWORK` | 构建容器 / sidecar 网络 |
| `BKS_CONTAINER_MOUNTS` | 额外容器挂载 |
| `BKS_RUN_IMAGE_ARCHIVE_HOST_FILE` | 宿主 run image 归档文件 |
| `BKS_CACHE_HOST_DIR` | 宿主缓存根目录 |
| `BKS_WORKSPACE_HOST_DIR` | 宿主构建工作区 |
| `BKS_RUNTIME_HOST_DIR` | 宿主 SDK 根目录，由 just 挂载 |
| `BKS_WHEELS_DIR` | 本地 Python 分发目录（wheel 与 sdist），显式输入 |
| `BKS_RUNTIME_IMAGE` | managed runtime sidecar 镜像 |
| `BKS_SIDECAR_TIMEOUT` | sidecar 启动超时 |
| `BKS_BUILDPACK_ALIASES` | buildpack 别名输入 |
| `BKS_RUNTIME_CONTAINER_ROOT` | sidecar 内 runtime volume 根 |
| `BKS_LOG_LEVEL` | 日志级别：`debug` / `info` / `warn` / `error` |
| `NO_COLOR` | 禁用彩色日志（标准变量） |

## 3. 宿主与容器对照

| 宿主 | 容器 | 说明 |
|---|---|---|
| `BKS_CACHE_HOST_DIR` | `CNB_CACHE_DIR` | 缓存根 / `/layers/cache` |
| `BKS_RUN_IMAGE_ARCHIVE_HOST_FILE` | `CNB_RUN_IMAGE_ARCHIVE` | run image 归档 |
| `BKS_RUNTIME_HOST_DIR` | `CNB_RUNTIME_DIR` | SDK 根目录 |
| `BKS_WORKSPACE_HOST_DIR` | `/cnb/work` | 构建工作区 |
| `BKS_DOCKER_HOST_SOCK` | `DOCKER_HOST` | 容器内 socket 地址 |

## 4. cnb 变量

| 变量 | 作用 |
|---|---|
| `CNB_REPO_ROOT` | 仓库根目录覆盖 |
| `CNB_ROOT_MARKERS` | 仓库根标记 |
| `LOCK_FILE` | lock 文件路径 |
| `CNB_LAYOUT_DIR` | layout 输出目录 |
| `CNB_RUN_USER` | lifecycle 运行用户 |
| `CNB_OCI_TOOL` | OCI 镜像工具 |
| `CNB_CONTAINER_CLI` | 容器 CLI |
| `CNB_MATERIALS_MIRROR` | 物料镜像前缀 |

## 5. 外部协议变量

这些属于 Docker / CNB / lifecycle，不能改名：

```text
DOCKER_HOST
XDG_RUNTIME_DIR
CNB_PLATFORM_API
CNB_TARGET_OS
CNB_TARGET_ARCH
CNB_TARGET_LIBC
CNB_APP_DIR
CNB_LAYERS_DIR
CNB_PLATFORM_DIR
CNB_REGISTRY_AUTH
CNB_RUN_IMAGE
CNB_RUN_IMAGE_ARCHIVE
CNB_LAYER_ARCHIVE
CNB_EXPORT_MODE
CNB_BUILDPACK_ALIASES
SOURCE_GET_URL
REQUIRED_BUILDPACKS
OUTPUT_IMAGE
CACHE_IMAGE
```

## 6. 网络参数

```text
CLI   --network host|bridge|none
ENV   BKS_CONTAINER_NETWORK
作用  构建容器与 sidecar
默认  不传，使用运行时默认
```

取值：

```text
host     共享宿主网络
bridge   运行时桥接网络
none     仅 loopback
（不传）  不添加 --network
```

## 6.1 buildpack 输入变量：三层优先级

buildpack 的输入变量（`BP_*` 与工具原生变量）按三层取值，高者覆盖低者：

```
① 运行时平台 env      app_desc / --env-file / --env  →  /platform/env/<KEY>
② builder 镜像 ENV    默认值，镜像构建时 --build-arg 可改
③ buildpack 内置兜底  代码里的最后默认值
```

同一层内再按变量名自身的优先级（官方 `BP_*` 优先于等价工具变量）。

| 类别 | 变量 | 归属 |
|---|---|---|
| 官方 Paketo | `BP_CPYTHON_VERSION`、`BP_CPYTHON_RM_SETUPTOOLS`、`BP_PIP_REQUIREMENT`、`BP_PIP_FIND_LINKS`、`BP_GO_VERSION`、`BP_NODE_VERSION`、`BP_NODE_OPTIMIZE_MEMORY`、`BP_LOG_LEVEL` | paketo |
| 我们自建 | `BP_GO_MIRROR` | ours |
| 工具原生 | `UV_*`、`GOPROXY`、`NPM_CONFIG_REGISTRY`、`FNM_NODE_DIST_MIRROR` | tool |

登记表见 [`buildpacks/paketo/variables.toml`](../../../buildpacks/paketo/variables.toml)。

### 6.2 buildpack.toml 的定位

`buildpack.toml` 的 `[[metadata.dependencies]]` 是**打包期**的依赖声明与供应链锚点
（uri + checksum），不是运行时接口——运行时配置一律走环境变量。
官方 Paketo 的 SDK 来源即声明在此；我们保留同样的字段，但镜像源可运行时覆盖。

## 7. 兼容

```text
本项目自己的旧变量：不保留，出现也不生效
官方 paketo 变量名：作为兼容别名保留（我们的名字优先）
```

### 7.1 buildpack 变量与官方名的关系

buildpack 输入变量**统一使用官方 paketo 的 `BP_*` 命名空间**：
`BKS_*` 属于 bksmartpacker、`CNB_*` 属于 cnb 工具与 CNB 协议，都不适合承载
buildpack 自身的开关。

因此当前不存在"我们自己的名字 + 官方名作别名"的情况；只有在**我们自创**变量时
才登记别名（历史例子：`BP_PYTHON_VERSION` → `BP_CPYTHON_VERSION`）。

如果将来引入自有命名空间（如 `LPB_*`），需整体迁移并保留 `BP_*` 作为兼容别名，
而不是逐个变量混用。

### 7.2 本项目自己的旧名映射

旧名到新名（仅本项目自己的变量）：

```text
RUNTIME                    → 删除
BKS_RUNTIME                → BKS_RUNTIME_MODE
BKS_EXPORT_MODE            → BKS_IMAGE_EXPORT_MODE
BKS_DOCKER_SOCK            → BKS_DOCKER_HOST_SOCK
BKS_RUN_IMAGE_ARCHIVE_FILE → BKS_RUN_IMAGE_ARCHIVE_HOST_FILE
BKS_RUNTIME_WORKSPACE      → BKS_WORKSPACE_HOST_DIR
BKS_RUNTIMES               → BKS_RUNTIME_HOST_DIR
BKS_RUNTIME_ROOT           → BKS_RUNTIME_CONTAINER_ROOT
MATERIALS_MIRROR           → CNB_MATERIALS_MIRROR
```
