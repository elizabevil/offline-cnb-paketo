# 环境变量命名收敛

> 状态：**历史 / 已实施**。命名已落地，保留为变更记录。

## 1. 背景

现有变量混用了：

- 宿主路径与容器路径
- 工具输入与工具输出
- 模式、镜像、文件、目录
- 历史别名

典型歧义：

```text
BKS_RUNTIME_MODE              不知道指运行时模式还是镜像
BKS_IMAGE_EXPORT_MODE          不知道导出的是什么
BKS_RUN_IMAGE_ARCHIVE_HOST_FILE
                         不知道是宿主文件还是容器路径
```

## 2. 命名规则

```text
<OWNER>_<SCOPE>_<ROLE>
```

角色：

```text
MODE          模式
IMAGE         镜像名
HOST_DIR      宿主目录
HOST_FILE     宿主文件
CONTAINER_*   容器内路径
CONTAINER_MOUNTS 容器挂载参数
```

规则：

```text
宿主路径必须带 HOST
容器路径必须带 CONTAINER 或使用 CNB_ 协议名
模式必须带 MODE
镜像必须带 IMAGE
不再保留别名
```

## 3. 建议改名

| 旧名 | 新名 | 原因 |
|---|---|---|
| `RUNTIME` | 删除 | 通用名，历史别名 |
| `BKS_RUNTIME` | `BKS_RUNTIME_MODE` | 值域是 `host/pind/dind`，不是镜像 |
| `BKS_EXPORT_MODE` | `BKS_IMAGE_EXPORT_MODE` | 明确导出对象是应用镜像 |
| `BKS_RUN_IMAGE_ARCHIVE_FILE` | `BKS_RUN_IMAGE_ARCHIVE_HOST_FILE` | 明确是宿主文件 |
| `BKS_RUNTIME_WORKSPACE` | `BKS_WORKSPACE_HOST_DIR` | 明确是宿主目录 |
| `BKS_RUNTIMES` | `BKS_RUNTIME_HOST_DIR` | 明确是宿主 SDK 根目录 |
| `BKS_RUNTIME_ROOT` | `BKS_RUNTIME_CONTAINER_ROOT` | 明确是容器内 runtime volume 根 |
| `BKS_DOCKER_SOCK` | `BKS_DOCKER_HOST_SOCK` | 明确是宿主 socket |
| `MATERIALS_MIRROR` | `CNB_MATERIALS_MIRROR` | 补 owner，属于 cnb |

## 4. 容器/本地对照

| 宿主 | 容器 | 说明 |
|---|---|---|
| `BKS_CACHE_HOST_DIR` | `CNB_CACHE_DIR` | 缓存根 / `/layers/cache` |
| `BKS_RUN_IMAGE_ARCHIVE_HOST_FILE` | `CNB_RUN_IMAGE_ARCHIVE` | run image 归档 |
| `BKS_RUNTIME_HOST_DIR` | `CNB_RUNTIME_DIR` | SDK 根目录 |
| `BKS_WORKSPACE_HOST_DIR` | `/cnb/work` | 容器内固定工作区 |

## 5. 保留不改的外部变量

这些是 Docker / CNB / lifecycle 契约，改名会破坏兼容：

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
CNB_RUN_IMAGE_ARCHIVE
CNB_LAYER_ARCHIVE
CNB_EXPORT_MODE
SOURCE_GET_URL
REQUIRED_BUILDPACKS
OUTPUT_IMAGE
CACHE_IMAGE
```

## 6. cnb 工具变量

保留 `CNB_` 前缀，但补齐缺失：

```text
CNB_REPO_ROOT
CNB_ROOT_MARKERS
CNB_LAYOUT_DIR
CNB_RUN_USER
CNB_OCI_TOOL
CNB_CONTAINER_CLI
CNB_BUILDPACK_ALIASES
CNB_MATERIALS_MIRROR
```

## 7. bksmartpacker 变量

自有变量：

```text
BKS_RUNTIME_MODE
BKS_RUNTIME_DRIVER
BKS_CONTAINER_CLI
BKS_INNER_CONTAINER_CLI
BKS_BUILDER_USER
BKS_BUILDER_USERNS
BKS_DOCKER_HOST_SOCK
BKS_IMAGE_EXPORT_MODE
BKS_CONTAINER_NETWORK
BKS_CONTAINER_MOUNTS
BKS_RUN_IMAGE_ARCHIVE_HOST_FILE
BKS_CACHE_HOST_DIR
BKS_WORKSPACE_HOST_DIR
BKS_RUNTIME_HOST_DIR
BKS_RUNTIME_IMAGE
BKS_SIDECAR_TIMEOUT
BKS_BUILDPACK_ALIASES
BKS_RUNTIME_CONTAINER_ROOT
```

`DOCKER_HOST` 保持标准变量，不新增 `BKS_DOCKER_HOST`。

## 8. 已实施

```text
代码、justfile、tests、当前文档已使用新名
旧名不保留
```

## 9. 不兼容策略

```text
不保留旧名
不加别名
旧变量出现时直接忽略
```

## 10. 影响文件

```text
script/tools/bksmartpacker_v3/pkg/container/env.go
script/tools/bksmartpacker_v3/pkg/container/config.go
script/tools/bksmartpacker_v3/pkg/container/config_test.go
script/tools/bksmartpacker_v3/pkg/builder/executors/sidecar.go
script/tools/bksmartpacker_v3/pkg/builder/executors/executor.go
script/tools/cnb/internal/env/env.go
project/offline-paketo-bk/justfile
project/offline-paketo-bk/tests/*.sh
docs/design/base/DES-009-env-vars.md
docs/design/base/DES-004-cache-layout.md
docs/guides/*
```

## 11. 验收

```text
go test ./...
just check
just doc-check
```

并确认：

```text
代码中没有旧变量名
文档中没有旧变量名
just 输出中只出现新变量名
```
