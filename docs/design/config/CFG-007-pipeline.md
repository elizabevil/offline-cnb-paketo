# pipeline.toml

> 状态：**当前实现（cnb/v2）**。协议规范见
> [PRT-004-pipeline-protocol.md](../base/protocol/PRT-004-pipeline-protocol.md)。
> 文件：`project/<name>/pipeline.toml`。

## 是什么

一个子项目的流水线声明：目标（target）、基础镜像、变体、镜像契约与阶段（stage）。

## 作用

把「构建哪些镜像、在哪些平台上、按什么顺序、用什么参数」变成可执行计划。

## 功能范围

- 管镜像构建编排、构建上下文生成（order / layout）与产出的归档
- 应用打包（s-mart）由 bksmartpacker 负责，不在 stage 里

## 结构

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo"

[project]
assets      = "../assets.toml"       # 物料清单，相对本文件
registry    = "localhost"
host_tool   = "script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"  # 可省略（默认值即此）

[[project.targets]]                  # 显式列出，不做矩阵展开
id       = "amd64-debian-gnu"
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"
default  = true

[project.materials]                  # 只声明 id，版本统一取清单
uv = {}

[base.debian]                        # 上游基础镜像，按平台区分
multi_arch = false

[base.debian.platforms]
linux-amd64 = "…debian:trixie-slim"
linux-arm64 = "…debian:trixie-slim-linuxarm64"

[variants.debian]
base = "debian"

[[images]]                           # 镜像契约（取代旧的 images.toml）
id       = "runtime-pind"
component = "runtime/pind"
mode     = "produce"
artifact = "runtime-pind-${target.variant}.tar"

[[stages]]                           # 阶段：kind = image | cnb | script | shell
name     = "builder"
needs    = ["base", "layout"]
kind     = "image"
image_id = "builder"
```

## 生命周期

```text
声明 → cnb pipeline plan（按 target 展开 → 校验 build_args/ARG → argv）
     → cnb pipeline run（按 needs 拓扑执行）
```

执行语义与占位符见 [DES-012-pipeline.md](../base/DES-012-pipeline.md)。
