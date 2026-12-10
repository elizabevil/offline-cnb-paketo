# pipeline.toml

> 状态：**当前实现（cnb/v2）**。协议规范见
> [PRT-004-pipeline-protocol.md](../base/protocol/PRT-004-pipeline-protocol.md)。
> 文件：`project/<name>/pipeline.toml`。

## 是什么

一个子项目的流水线声明：构建矩阵（targets）、物料、镜像（上游/变体/契约）与阶段（stages）。

## 作用

把「构建哪些镜像、在哪些平台上、按什么顺序、用什么参数」变成可执行计划。

## 功能范围

- 管镜像构建编排、构建上下文生成（order / layout）与产出的归档
- 应用打包（s-mart）由 bksmartpacker 负责，不在 stage 里

## 结构

顶层只有四个域，一个域一个命名空间：

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo"

# ── 镜像：输出矩阵 + 前缀 + 上游 + 变体 + 契约 ──
[images]
registry = "localhost"                # 可省略（默认 localhost）

[[images.targets]]                    # 镜像输出矩阵：显式列出，不做矩阵展开
id       = "amd64-debian-gnu"
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"

[[images.upstreams]]                  # 上游基础镜像，按平台区分
id         = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "…debian:trixie-slim"
linux-arm64 = "…debian:trixie-slim-linuxarm64"

[[images.variants]]                   # 变体只声明用哪个上游
id   = "debian"
base = "upstreams.debian"

[[images.contracts]]                  # 镜像契约（取代旧的 images.toml）
id          = "runtime-pind"
description = "runtime sidecar：pind"   # 只做说明
artifact    = "runtime-pind-${target.variant}.tar"

# ── 物料：每个平台需要哪些（版本统一取清单）──
[materials]
manifest = "../assets.toml"           # 物料清单，相对本文件

[materials.use]
linux-amd64 = ["uv"]
linux-arm64 = ["uv"]

# ── 执行：执行器 + 阶段 ──
[stages]
host = "script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"   # 可省略（默认值即此）

[[stages.image]]                     # 阶段按 kind 分表：image | cnb | script | shell
name     = "builder"
needs    = ["base", "layout"]
image    = "builder"
```

## 规则

- `[[images.targets]]` 是镜像输出矩阵；target 的 `variant` 引用 `[[images.variants]].id`；变体只支持部分平台时不建
  对应 target，变体本身没有架构字段
- `[[images.variants]].base` / `.prep` 是带命名空间的引用：`upstreams.<id>`，
  id 不存在或前缀写错都在 Validate 阶段报错
- `[materials.use]` 的键必须是 target 用到的平台；没有「默认所有平台」
- `[[images.upstreams]]` 的 `multi_arch = true` 用 `image`，否则逐平台声明

## 生命周期

```text
声明 → cnb pipeline plan（按 target 展开 → 校验 build_args/ARG → argv）
     → cnb pipeline run（按 needs 拓扑执行）
```

执行语义与占位符见 [DES-012-pipeline.md](../base/DES-012-pipeline.md)。
