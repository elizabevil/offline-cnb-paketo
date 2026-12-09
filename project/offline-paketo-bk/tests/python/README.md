# Python 离线构建验收（L6）

> 目录定位：**Python 的离线构建验收**——验"应用能否真的被构建出来"，
> 而非"零件是否正确"。属验收分层 L6，见
> [DES-014-verification-levels.md](../../../../docs/design/base/DES-014-verification-levels.md)。
>
> 覆盖：在线 / 离线 / 私库包 / 源码包 / 多模块 / 缓存复用。
> 缓存只是其中一条断言，不是这个目录的全部目的。

## 1. 目录内容

| 文件 | 职责 |
|---|---|
| `python-matrix.sh` | 用例编排 + 断言（唯一入口） |
| `../lib/matrix.sh` | 与 Go/Node 矩阵共用的断言、target 推导与构建封装 |

输入准备不在这里，各自归位：

| 位置 | 职责 |
|---|---|
| `../../fixtures/py-wheels/` | **预置依赖**（各夹具共用一份，入库）；构建时只读挂载为 `BKS_WHEELS_DIR` |
| `../../scripts/wheelhouse.sh` | 仅 `py-real` 用：现场下载上游依赖到 `.cache/deps/wheels/` |
| `../../fixtures/py-real/prepare.sh` | 该夹具的准备：现场拉取 microblog 并组装 |

## 2. 用例

| 用例 | 验证 |
|---|---|
| `case_online` | 放开网络构建成功；uv 缓存写入共享缓存；首次构建有下载 |
| `case_ok` | 离线（`UV_NO_INDEX=1` + 断网）构建成功；日志出现 `no-index: true`；`find-links` 指向挂载的 wheel 目录 |
| `case_repeat_build` | 二次构建成功且 find-links 稳定（不声称验证缓存复用） |
| `case_private_missing` | 缺私库包时构建失败，且报错点名 `cw-cornerstone` |
| `case_multi_version` | 多 Python 版本共存：3.11 / 3.12 / 3.13 / 3.14 各取 uv 解析到的最新 patch，逐个命中自己的解释器；升序切换 + 降级回最低版本都不复用旧解释器；所有版本在 `install/` 下共存 |
| `case_rm_setuptools` | 设 `BP_CPYTHON_RM_SETUPTOOLS=1` 后：解释器层 setuptools 被移除，sdist 仍能离线构建（后端来自物料 `/cnb/share/python/backends/setuptools`） |

`case_multi_version` 会把 `py-poetry` 按版本复制成若干临时夹具（只改
`app_desc.yaml` 的 `BP_CPYTHON_VERSION`）：

- 版本列表默认 `3.11 3.12 3.13 3.14`，可用 `BKS_PY_VERSIONS="3.11 3.13"` 覆盖
- 每个版本首次需要联网预热解释器；某个版本预热失败只 SKIP 该版本，不中断用例
- 全量运行时总会跑；只指定个别夹具时，仅当目标含 `py-poetry` 才跑

基线选 `py-poetry` 是因为它只依赖 `idna`（`py3-none-any`），四个版本都能离线装。
**注意**：共享 wheel 池里的二进制 wheel 只有 `cp311` 标签（`py-native` 用的就是这些），
所以跨版本的用例只覆盖"解释器 + venv + 构建后端 + 纯 Python 依赖"这条链，
**不覆盖各版本的 ABI 专属 wheel**；要覆盖得为每个 minor 单独备 wheel 池。

阶段顺序：`phase online` → `phase offline` → `phase private` → `phase versions` → `phase strip`。

## 3. 夹具

| 夹具 | 覆盖 |
|---|---|
| `py-pure` | 纯 wheel 依赖 |
| `py-native` | 二进制 wheel 依赖 |
| `py-multi` | 多模块 |
| `py-sdist` | 源码包 |
| `py-poetry` | poetry-core 后端（构建隔离的后端来自镜像 `/cnb/share/python/backends/`） |
| `py-real` | 真实项目（microblog，按提交现场拉取；依赖亦需现场下载） |
| `py-private` | 私库包（公网没有，在 `py-wheels/` 中提供） |
| `py-pkgs` | 包根 `pkgs/`（对齐真实项目 bk_sops）；**未接入矩阵**——按设计由运维显式传 `BKS_WHEELS_DIR=<夹具>/pkgs`，平台不自动识别 |
| `py-vendor` | 源码树内 `app/vendor/`（对齐官方 `BP_PIP_DEST_PATH`）；**尚未接入矩阵** |

## 4. 运行

```bash
# 全量
just --justfile project/offline-paketo-bk/justfile test-python-matrix

# 单个夹具
just --justfile project/offline-paketo-bk/justfile test-python-matrix py-sdist
```

前置：

- builder 镜像已存在：`just --justfile project/offline-paketo-bk/justfile builder`
- podman 可用
- 联网：仅 `py-real` 需要（拉源码与依赖）；其余夹具依赖已预置，离线用例全程断网

## 5. 隔离

缓存、wheelhouse、产物、日志都在 `.cache/{project,runs,deps}` 下，不碰生产缓存
（路径由项目 justfile 的 `BKS_TEST_CACHE` / `BKS_TEST_OUT` / `BKS_TEST_LOGS`
决定，可覆盖）：

| 目录 | 内容 |
|---|---|
| `.cache/project/offline-paketo-bk/matrix-cache` | 构建缓存（解释器、uv 缓存） |
| `.cache/deps/wheels` | 现场下载的依赖（仅 py-real，`BKS_TEST_WHEELS`） |
| `.cache/runs/offline-paketo-bk/out` | 打包产物 |
| `.cache/runs/offline-paketo-bk/logs` | 构建日志（断言读它） |
| `.cache/deps/upstream` | py-real 现场拉取的源码与组装结果（`BKS_TEST_SRC`） |
