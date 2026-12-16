# 参数与环境变量管理

> 状态：**当前实现**。
> 变量全量登记（owner 与 readers）见 [`project/build-vars.toml`](../../../project/build-vars.toml)。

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

命名空间：

```text
BP_*    buildpack 输入（官方 paketo 与我们自建共用）
BKS_*   bksmartpacker 工具
CNB_*   CNB 协议 —— 只有官方规范那一份，我们不新增
CNBX_*  我们自建（cnb 工具、离线基座的实现细节）
```

`CNB_` 与 `CNBX_` 的边界以**官方 lifecycle 二进制为准**：官方 lifecycle 读取的
`CNB_*`（`CNB_APP_DIR`、`CNB_TARGET_ARCH`、`CNB_PLATFORM_API` …）不能改名；
其余 `CNB_*` 属我们自建，一律 `CNBX_*`。这样一条 grep 就能分开两套命名空间。

角色：

```text
MODE              模式
IMAGE             镜像名
HOST_DIR          宿主目录
HOST_FILE         宿主文件
HOST_SOCK         宿主 socket
CONTAINER_*       容器内路径或参数
```

## 2. 变量总览

| 组 | 写 | 读 |
|---|---|---|
| `BKS_*` | just / 宿主环境 | bksmartpacker |
| `CNB_*` | 平台 / lifecycle | lifecycle、buildpack |
| `CNBX_*` | 平台 / 镜像 / just | cnb 工具、buildpack |
| `BP_*` 与工具原生 | app_desc / --env / 镜像 ENV | buildpack |

### 2.1 bksmartpacker（`BKS_*`）

写：just / 宿主环境；读：bksmartpacker。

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

### 2.2 宿主 → 容器

宿主变量由 just / 调用方写，容器侧变量由 bksmartpacker 写（镜像 ENV、platform env 或容器 env）。

| 宿主 | 容器 | 读 | 说明 |
|---|---|---|---|
| `BKS_CACHE_HOST_DIR` | `CNB_CACHE_DIR` | buildpack | 缓存根 / `/layers/cache` |
| `BKS_RUN_IMAGE_ARCHIVE_HOST_FILE` | `CNBX_RUN_IMAGE_ARCHIVE` | cnb | run image 归档 |
| `BKS_RUNTIME_HOST_DIR` | `CNBX_RUNTIME_DIR` | buildpack | SDK 根目录 |
| `BKS_WORKSPACE_HOST_DIR` | `/cnb/work` | lifecycle | 构建工作区 |
| `BKS_DOCKER_HOST_SOCK` | `DOCKER_HOST` | lifecycle | 容器内 socket 地址 |
| builder 镜像 | `CNBX_CACHE_TARGET` | buildpack | 缓存 target `linux-<arch>-<libc>`（见 §2.3） |

### 2.3 `CNB_*` —— CNB 协议（不能改名）

写：平台（bksmartpacker）或 lifecycle；读：lifecycle、buildpack。

| 变量 | 写 | 读 | 说明 |
|---|---|---|---|
| `CNB_APP_DIR` | lifecycle | buildpack | 应用目录 |
| `CNB_LAYERS_DIR` | lifecycle | buildpack | 层目录 |
| `CNB_PLATFORM_DIR` | lifecycle | buildpack | platform 目录 |
| `CNB_CACHE_DIR` | bksmartpacker | buildpack | 缓存根 `/layers/cache` |
| `CNB_LAYOUT_DIR` | bksmartpacker | cnb | layout 输出目录 |
| `CNB_PLATFORM_API` | bksmartpacker | lifecycle | platform API 版本（`0.11`） |
| `CNB_TARGET_OS` / `CNB_TARGET_ARCH` | bksmartpacker（`--platform`） | lifecycle | 目标平台声明 |
| `CNB_TARGET_DISTRO_NAME` / `CNB_TARGET_DISTRO_VERSION` | lifecycle | lifecycle | 目标发行版 |
| `CNB_REGISTRY_AUTH` | bksmartpacker | lifecycle | 镜像仓库凭证 |
| `CNB_RUN_IMAGE` | bksmartpacker | lifecycle | run image |
| `CNB_USER_ID` / `CNB_GROUP_ID` | 镜像 ENV | lifecycle | builder 用户 |

### 2.4 `CNBX_*` —— 我们自建

写：平台 / 镜像 / just；读：cnb 工具、buildpack。

| 变量 | 写 | 读 | 说明 |
|---|---|---|---|
| `CNBX_CACHE_TARGET` | bksmartpacker（从 builder 镜像推导） | buildpack | 缓存 target `linux-<arch>-<libc>` |
| `CNBX_SHELL_DIR` | 镜像 ENV / just | buildpack | 容器内共享 shell 库目录 |
| `CNBX_TOOL` | 镜像 ENV | buildpack | 容器内 cnb 工具路径 |
| `CNBX_RUNTIME_DIR` | 镜像 ENV / just 挂载 | buildpack | 容器内运行时根目录 |
| `CNBX_OCI_TOOL` | 宿主 env | cnb | OCI 镜像工具 |
| `CNBX_CONTAINER_CLI` | 宿主 env | cnb | 容器 CLI |
| `CNBX_MATERIALS_MIRROR` | 宿主 env | cnb | 物料镜像前缀 |
| `CNBX_REPO_ROOT` | 宿主 env | cnb | 仓库根目录覆盖 |
| `CNBX_RUN_USER` | 宿主 env | cnb | lifecycle 运行用户 |
| `CNBX_VERSION` | pipeline build arg | Dockerfile | cnb 工具版本 |
| `CNBX_PLATFORM` | just 调用方 | just | 目标平台选择 |
| `CNBX_BIN` / `CNBX_BIN_PATH` | 宿主 env | 脚本 | cnb 可执行文件路径 |
| `CNBX_ASSETS` / `CNBX_PROFILE` | 宿主 env | just | 物料清单 / 流水线配置覆盖 |
| `CNBX_EXPORT_MODE` | bksmartpacker | cnb | 导出方式 |
| `CNBX_LAYER_ARCHIVE` | bksmartpacker | cnb | 层归档路径 |
| `CNBX_RUN_IMAGE_ARCHIVE` | bksmartpacker | cnb | run image 归档路径 |
| `CNBX_BUILDPACK_ALIASES` | bksmartpacker | cnb | buildpack 别名 |
| `CNBX_RUNTIMES` | 宿主 env | 测试脚本 | 运行时目录（e2e 用） |
| `CNBX_DIND_BRIDGE` / `CNBX_DIND_IP_FORWARD` / `CNBX_DIND_IPTABLES` | 镜像 ENV | dind 入口脚本 | 网络参数 |

### 2.5 `BP_*` 与工具原生变量 —— buildpack 输入

三层优先级（高者覆盖低者）：

```text
① 运行时平台 env      app_desc / --env-file / --env  →  /platform/env/<KEY>
② builder 镜像 ENV    默认值，镜像构建时 --build-arg 可改
③ buildpack 内置兜底  代码里的最后默认值
```

同一层内再按变量名自身的优先级（官方 `BP_*` 优先于等价工具变量）。

| 变量 | 读 | 归属 |
|---|---|---|
| `BP_CPYTHON_VERSION` | cpython | paketo 官方 |
| `BP_CPYTHON_RM_SETUPTOOLS` | cpython | paketo 官方 |
| `BP_PIP_REQUIREMENT` | pip-install | paketo 官方 |
| `BP_PIP_FIND_LINKS` | pip-install, poetry-install | paketo 官方 |
| `BP_GO_VERSION` | go-dist | paketo 官方 |
| `BP_NODE_VERSION` | node-engine | paketo 官方 |
| `BP_NODE_OPTIMIZE_MEMORY` | node-engine | paketo 官方 |
| `BP_LOG_LEVEL` | 全部 buildpack | paketo 官方 |
| `BP_GO_MIRROR` | go-dist | 我们自建 |
| `BP_BUILDER_LIBC` | cpython, go-build, go-dist, node-engine, npm-install | 我们自建 |
| `CPYTHON_INSTALL_TIMEOUT` | cpython | 我们自建 |
| `FNM_PATH` | node-engine | 我们自建 |
| `UV_BIN` | cpython, pip, pip-install, poetry-install | 我们自建 |
| `UV_*`（`UV_INDEX_URL` 等） | cpython, pip, pip-install, poetry-install | 工具原生 |
| `GOPROXY` | go-build | 工具原生 |
| `NPM_CONFIG_REGISTRY` | npm-install | 工具原生 |
| `FNM_NODE_DIST_MIRROR` | node-engine | 工具原生 |
| `CGO_ENABLED` | go-build | 标准变量 |
| `HTTP_PROXY` / `HTTPS_PROXY` | 全部 | 标准变量 |
| `BKS_PY_WHEELS_ROOT` | pip-install, poetry-install | 平台注入 |

### 2.6 外部协议变量

这些属于 Docker / CNB / lifecycle，不能改名：

```text
DOCKER_HOST
XDG_RUNTIME_DIR
CNB_PLATFORM_API
CNB_TARGET_OS
CNB_TARGET_ARCH
CNB_APP_DIR
CNB_LAYERS_DIR
CNB_PLATFORM_DIR
CNB_REGISTRY_AUTH
CNB_RUN_IMAGE
SOURCE_GET_URL
REQUIRED_BUILDPACKS
OUTPUT_IMAGE
CACHE_IMAGE
```

## 3. 网络参数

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

## 4. buildpack.toml 的定位

`buildpack.toml` 的 `[[metadata.dependencies]]` 是**打包期**的依赖声明与供应链锚点
（uri + checksum），不是运行时接口——运行时配置一律走环境变量。
官方 Paketo 的 SDK 来源即声明在此；我们保留同样的字段，但镜像源可运行时覆盖。

## 5. 兼容

```text
本项目自己的旧变量：不保留，出现也不生效
官方 paketo 变量名：作为兼容别名保留（我们的名字优先）
```

### 5.1 buildpack 变量与官方名的关系

buildpack 输入变量**统一使用官方 paketo 的 `BP_*` 命名空间**：
`BKS_*` 属于 bksmartpacker、`CNB_*` 属于 CNB 协议、`CNBX_*` 属于我们自建，
都不适合承载 buildpack 自身的开关。

因此当前不存在"我们自己的名字 + 官方名作别名"的情况；只有在**我们自创**变量时
才登记别名（历史例子：`BP_PYTHON_VERSION` → `BP_CPYTHON_VERSION`）。

如果将来引入自有命名空间（如 `LPB_*`），需整体迁移并保留 `BP_*` 作为兼容别名，
而不是逐个变量混用。

### 5.2 本项目自己的旧名映射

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
MATERIALS_MIRROR           → CNBX_MATERIALS_MIRROR
```
