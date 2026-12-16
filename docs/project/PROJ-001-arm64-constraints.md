# arm64 测试约束

> 项目级约束，可随时修改。通用规范见 `docs/ai/AI-001-agents.md`。

## 前置条件

1. **qemu binfmt**：amd64 宿主要能跑 arm64 容器

   ```bash
   podman run --rm --platform linux/arm64 docker.io/library/debian:trixie-slim uname -m
   # 期望 aarch64；报 exec format error 需装 qemu-user-static + binfmt-support
   ```

2. **物料按平台分开**：`bundle/linux-arm64/binaries/` 与 amd64 是两套
3. **镜像 tag 带架构**：`localhost/offline-paketo-bk/builder:arm64-debian-gnu`

## 命令

```bash
cd /home/debi/IdeaProjects/Learn-cnb-paketo

# 1) 补齐 arm64 物料（缺哪个补哪个；verify 会列出 broken）
script/bin/cnb-linux-amd64 materials fetch  --platform linux-arm64 --file project/assets.toml
script/bin/cnb-linux-amd64 materials verify --platform linux-arm64 --file project/assets.toml

# 2) 构建 arm64 builder
CNBX_PLATFORM=linux/arm64 just --justfile project/offline-paketo-bk/justfile builder debian

# 3) 矩阵（按语言单独跑）
#    PLATFORM=linux-arm64 与 CNBX_PLATFORM=linux/arm64 等价（justfile 与测试脚本都认）
CNBX_PLATFORM=linux/arm64 just --justfile project/offline-paketo-bk/justfile test-python-matrix
CNBX_PLATFORM=linux/arm64 just --justfile project/offline-paketo-bk/justfile test-go-matrix
CNBX_PLATFORM=linux/arm64 just --justfile project/offline-paketo-bk/justfile test-node-matrix
```

## 已知缺陷（判据与状态）

| 缺陷 | 判据 | 状态 | 出处 |
|---|---|---|---|
| arm64 Python buildpack 仍可能下载 x86_64 运行时 | 日志出现 `cpython-*-linux-x86_64-gnu` | 未修复；arm64 Go 已验证 | [GUD-009-pitfalls](../guides/troubleshooting/GUD-009-pitfalls.md) 第 21 条 |

## 失败时的取证清单

```bash
tail -20 .cache/runs/offline-paketo-bk/logs/matrix-python.log
tail -30 .cache/runs/offline-paketo-bk/logs/py-pure.log
ls .cache/project/offline-paketo-bk/matrix-cache/targets/
```

arm64 与 amd64 的缓存按 target（`linux-arm64-gnu` / `linux-amd64-gnu`）分开，互不影响。
