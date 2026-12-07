# Python 离线构建验收（L6）

> 目录定位：**Python 的离线构建验收**——验"应用能否真的被构建出来"，
> 而非"零件是否正确"。属验收分层 L6，见
> [verification-levels.md](../../../docs/design/base/verification-levels.md)。
>
> 覆盖：在线 / 离线 / 私库包 / 源码包 / 多模块 / 缓存复用。
> 缓存只是其中一条断言，不是这个目录的全部目的。

## 1. 目录内容

| 文件 | 职责 |
|---|---|
| `python-matrix.sh` | 用例编排 + 断言（唯一入口） |
| `lib.sh` | 断言与日志 helper |

输入准备不在这里，各自归位：

| 位置 | 职责 |
|---|---|
| `../../fixtures/py-wheels/` | **预置依赖**（各夹具共用一份，入库）；构建时只读挂载为 `BKS_WHEELS_DIR` |
| `../../scripts/wheelhouse.sh` | 仅 `py-real` 用：现场下载上游依赖到 `.cache/test-wheels/` |
| `../../fixtures/py-real/prepare.sh` | 该夹具的准备：现场拉取 microblog 并组装 |

## 2. 用例

| 用例 | 验证 |
|---|---|
| `case_online` | 放开网络构建成功；uv 缓存写入共享缓存；首次构建有下载 |
| `case_ok` | 离线（`UV_NO_INDEX=1` + 断网）构建成功；日志出现 `no-index: true`；`find-links` 指向挂载的 wheel 目录 |
| `case_reuse` | 二次构建解析到同一个 find-links（缓存复用） |
| `case_private_missing` | 缺私库包时构建失败，且报错点名 `cw-cornerstone` |

## 3. 夹具

| 夹具 | 覆盖 |
|---|---|
| `py-pure` | 纯 wheel 依赖 |
| `py-native` | 二进制 wheel 依赖 |
| `py-multi` | 多模块 |
| `py-sdist` | 源码包 |
| `py-real` | 真实项目（microblog，按提交现场拉取；依赖亦需现场下载） |
| `py-private` | 私库包（公网没有，在 `py-wheels/` 中提供） |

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

缓存、wheelhouse、产物、日志都在 `.cache/test-*` 下，不碰生产缓存：

| 目录 | 内容 |
|---|---|
| `.cache/test-cache` | 构建缓存（解释器、uv 缓存） |
| `.cache/test-wheels` | 现场下载的依赖（仅 py-real） |
| `.cache/test-out` | 打包产物 |
| `.cache/test-logs` | 构建日志（断言读它） |
| `.cache/test-src` | py-real 现场拉取的源码与组装结果 |
