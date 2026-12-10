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

顶层三段，一个域一个命名空间：

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo"

# ── 物料：每个平台需要哪些（版本统一取清单）──
[materials]
manifest = "../assets.toml"           # 物料清单，相对本文件

[materials.use]
linux-amd64 = ["uv"]
linux-arm64 = ["uv"]

# ── 镜像：产出矩阵 + 上游 + 变体 + 产出 + 读入 ──
[images]
output_registry = "localhost"        # 可省略（默认 localhost）

[[images.targets]]                    # 产出矩阵：显式列出，不做矩阵展开
id       = "amd64-debian-gnu"
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"

[[images.upstreams]]                  # 上游基础镜像，按平台区分
id         = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "…debian:trixie-slim"

[[images.variants]]                   # 变体只声明用哪个上游
id   = "debian"
base = "upstreams.debian"

[[images.outputs]]                    # 产出：身份 + 配方 + 产物位置
id          = "runtime-pind"
description = "runtime sidecar（pind）：本项目产出"
command     = "../../script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
dockerfile  = "docker/variants/${target.variant}/runtime-pind.dockerfile"
outdir      = "${runtime.bundle}/${target.platform}/images"
artifact    = "runtime-pind-${target.variant}.tar"

[[images.inputs]]                     # 读入：别处产出的归档
id          = "runtime-pind"
description = "上游 offline-paketo 产出的 runtime sidecar（pind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-pind-${target.variant}.tar"

# ── 步骤：纯执行 ──
[[stages.cnb]]                         # 阶段按 kind 分表：cnb | script | shell
name    = "order"
command = "../../script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
args    = ["generate", "buildpack-order", "--dir", "../../buildpacks/paketo"]
```

## 规则

- `[[images.targets]]` 是镜像产出矩阵；target 的 `variant` 引用 `[[images.variants]].id`；
  变体只支持部分平台时不建对应 target，变体本身没有架构字段
- `[[images.variants]].base` / `.prep` 是带命名空间的引用：`upstreams.<id>`，
  id 不存在或前缀写错都在 Validate 阶段报错
- `[[images.outputs]]` 的 `command` 是可执行文件（必填）；cnb 子命令在 `args[0]`
- 配置里的路径一律相对 pipeline.toml 目录；协议展开成绝对路径写进 argv
- `[[images.outputs]].outdir` + `artifact` 成对出现；不写 = 只产出镜像引用
- `[materials.use]` 的键必须是 target 用到的平台；没有「默认所有平台」

## 生命周期

```text
声明 → cnb pipeline plan（按 target 展开 → 校验 build_args/ARG → argv）
     → cnb pipeline run（按 needs 拓扑执行）
```

执行语义与占位符见 [DES-012-pipeline.md](../base/DES-012-pipeline.md)。
