# Node 离线构建验收（L6）

> 目录定位：**Node 的离线构建验收**——验"应用能否真的被构建出来"，
> 属验收分层 L6，见 [DES-014-verification-levels.md](../../../../docs/design/base/DES-014-verification-levels.md)。
>
> 覆盖：在线 / 离线 / 私有包 / 多版本 / 缓存复用。

## 1. 目录内容

| 文件 | 职责 |
|---|---|
| `node-matrix.sh` | 用例编排 + 断言（唯一入口） |
| `../lib/matrix.sh` | 与 Python / Go 矩阵共用的脚手架（断言、target 推导、构建封装） |

## 2. 用例

| 用例 | 验证 |
|---|---|
| `case_online` | 联网构建成功；日志报告实际运行时版本；Node 运行时落到 `<cache>/targets/<t>/node`；npm 缓存写入 `<cache>/targets/<t>/npm` |
| `case_offline` | **真断网**（`BKS_CONTAINER_NETWORK=none`）+ `npm_config_offline=true` 构建成功；日志「cache hit」；`npm-install complete` |
| `case_repeat` | 不清缓存再构建一次，仍成功 |
| `case_versions`（`BKS_MATRIX_FULL=1`） | 18.20.4 / 20.19.0 / 22.21.0 各预热一次，离线命中**正确版本**；三个运行时并存；只请求 `18` 时命中该 major 最新 patch；降级回 18.20.4 |
| `case_private`（`BKS_MATRIX_FULL=1`） | `node-private` 在断网下构建失败，报错点名 `@fixture-private/missing` |

阶段顺序：`phase online` → `phase offline`（full 模式追加 `phase versions` → `phase private`）。

## 3. 与 Python 的差异

| 依赖 | 离线来源 | 判定依据 |
|---|---|---|
| Node 运行时 | `node-engine` 的持久缓存 `<cache>/targets/<t>/node/node-versions` | 日志「⏭️ cache hit」+ `node-engine complete: node<版本>` |
| npm 依赖 | `npm_config_cache=<cache>/targets/<t>/npm` | 断网下 `npm-install complete` |

Node 没有 Python 的 find-links 机制，离线靠 **npm 原生开关** `npm_config_offline=true`
（构建包不需要改代码，只在矩阵里注入）。

## 4. 运行

```bash
# 默认：online + offline
just --justfile project/offline-paketo-bk/justfile test-node-matrix

# 全量：追加 versions + private（会下载 3 个 Node 运行时）
BKS_MATRIX_FULL=1 just --justfile project/offline-paketo-bk/justfile test-node-matrix

# 只跑一个夹具
just --justfile project/offline-paketo-bk/justfile test-node-matrix node-express
```

前置：`just builder` 已生成 builder 镜像；宿主 podman 可用。

环境变量：

| 变量 | 作用 |
|---|---|
| `BUILDER_IMAGE` | 覆盖 builder 镜像（默认按 `REGISTRY`/`CNBX_PLATFORM`/变体推导） |
| `BKS_TEST_CACHE` / `BKS_TEST_OUT` / `BKS_TEST_LOGS` | 覆盖缓存 / 产物 / 日志目录 |
| `BKS_MATRIX_FULL=1` | 追加 `versions` 与 `private` 阶段 |

## 5. 夹具

| 夹具 | 用途 |
|---|---|
| `fixtures/node-express/` | express 4.21.2 + 传递依赖，`package-lock.json` 固定（online/offline/versions） |
| `fixtures/node-private/` | 依赖内网私有包 `@fixture-private/missing`（private 用例） |
