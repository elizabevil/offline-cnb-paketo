# Go 离线构建验收（L6）

> 目录定位：**Go 的离线构建验收**——验"应用能否真的被构建出来"，
> 属验收分层 L6，见 [DES-014-verification-levels.md](../../../../docs/design/base/DES-014-verification-levels.md)。
>
> 覆盖：在线 / 离线 / 缓存复用（SDK 与模块缓存）。

## 1. 目录内容

| 文件 | 职责 |
|---|---|
| `go-matrix.sh` | 用例编排 + 断言（唯一入口） |
| `../lib/matrix.sh` | 与 Python / Node 矩阵共用的脚手架（断言、target 推导、构建封装） |

## 2. 用例

| 用例 | 验证 |
|---|---|
| `case_online` | 联网构建成功；Go SDK 落到持久缓存 `<cache>/targets/<t>/go/sdk/go<ver>`；模块缓存写入 `<cache>/shared/gomod` |
| `case_offline` | **真断网**（`BKS_CONTAINER_NETWORK=none`）+ `GOPROXY=off` 构建成功；日志「使用缓存的 Go SDK」；**没有** `⬇️` 下载行 |
| `case_repeat` | 不清缓存再构建一次，仍成功（缓存稳定） |
| `case_versions`（full） | 1.25.14 / 1.26.11 / 1.27.5 各预热一次，离线命中缓存；缓存三份并存；降级回 1.25.14；只请求 `1.25` 时解析到最新 patch 1.25.14；全程 `GOTOOLCHAIN=local` 且不得出现 `downloading go1.` |
| `case_private`（full） | `go-private` 夹具在 `GOPROXY=off` 下构建失败，且报错点名私有模块路径 |
| `case_env_priority` | 环境变量优先级：运行时注入（platform env）> builder 镜像 ENV > buildpack 内置兜底；验 `GOPROXY`（模块代理）与 `BP_GO_MIRROR`（SDK 下载源）两个变量 |

阶段顺序：`phase online` → `phase offline` → `phase env-priority`
（`BKS_MATRIX_FULL=1` 时在 offline 之后追加 `phase versions` → `phase private`）。

## 3. Go 版本规则

**仅支持 Go 1.21 及以上版本**；请求低于 1.21 的 SDK（如 `BP_GO_VERSION=1.20`）会直接失败并给出明确错误。
**只维护"每个 minor 的最新 patch"，不提供中间版本的常规路径。**

| 请求 | 行为 |
|---|---|
| `BP_GO_VERSION=1.27` | 解析该 minor 的**最新 patch**（当前 1.27.5 / 1.26.11 / 1.25.14） |
| `BP_GO_VERSION=1.27.5` | 原样使用（**版本号本身即开关**，用于固定到具体 patch） |
| 不设置 | 取 `go.mod` 的 `go` 指令，同样按上面两条处理 |
| `BP_GO_VERSION=1.20.x` / `go.mod` 的 go < 1.21 | 报错退出（不再支持 Go 1.21 之前的 SDK） |

解析顺序：go.dev 的稳定版列表 → 镜像目录页 → 本地缓存/挂载里该 minor 的最新
（离线时自然回退到本地，仍可构建）。

`go-dist` **不再执行 `go version` 探测**：版本直接读 `<GOROOT>/VERSION` 首行，
避免 `GOTOOLCHAIN=auto` 在模块目录里触发工具链下载。

## 4. 与 Python 的差异（重要）

Python 的离线靠显式 `UV_NO_INDEX=1` + `find-links` 指向挂载的 wheel 目录；**Go 没有这种机制**：

| 依赖 | 离线来源 | 判定依据 |
|---|---|---|
| Go SDK | `go-dist` 的持久缓存 | 日志「⏭️ 使用缓存的 Go SDK」，且无 `⬇️` 下载行 |
| 第三方模块 | `GOMODCACHE=<cache>/shared/gomod` | `GOPROXY=off` 下构建仍成功 |

所以 **SDK 只需下载一次**：`phase online` 负责下载并落缓存，`phase offline` 必须命中缓存。
若缓存里没有 SDK，`case_offline` 会记 SKIP 而不是 FAIL——避免"没预热"被误判成功能坏了。

## 5. 运行

```bash
# 默认：online + offline，两个夹具
just --justfile project/offline-paketo-bk/justfile test-go-matrix

# 只跑一个夹具
just --justfile project/offline-paketo-bk/justfile test-go-matrix go-deps
```

前置：`just builder` 已生成 builder 镜像；宿主 podman 可用。

环境变量：

| 变量 | 作用 |
|---|---|
| `BUILDER_IMAGE` | 覆盖 builder 镜像（默认按 `REGISTRY`/`CNBX_PLATFORM`/变体推导） |
| `BKS_TEST_CACHE` / `BKS_TEST_OUT` / `BKS_TEST_LOGS` | 覆盖缓存 / 产物 / 日志目录 |
| `BKS_MATRIX_FULL=1` | 追加 `versions`（多 Go 版本）与 `private`（私有模块）阶段 |

## 5. 环境变量优先级验证

验"运行时平台 env > builder 镜像 ENV > buildpack 内置兜底"这条链。

```bash
bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/go/verify-env-priority.sh
```

| 用例 | 验证 |
|---|---|
| `env-default` | 不注入变量时，构建期读到镜像 ENV 的默认值（`index` 行） |
| `env-override` | 注入 `UV_INDEX_URL` 后，构建期读到注入值（覆盖镜像 ENV） |

脚本自建探针夹具（`app_desc.yaml` + 空 `requirements.txt`），
只写 `.cache/runs/offline-paketo-bk/`，不碰生产缓存与产物。
日志：`/home/debi/IdeaProjects/Learn-cnb-paketo/.cache/runs/offline-paketo-bk/logs/env-priority.log`
