# 流水线执行细节

> 状态：**当前实现（cnb/v2）**。协议规范见
> [PRT-004-pipeline-protocol.md](protocol/PRT-004-pipeline-protocol.md)。

本文讲**一条配置如何被执行**。架构与流程见 [DES-001-architecture.md](DES-001-architecture.md)。

## 1. 路径链条（project → assets → bundle）

三层配置，两跳相对引用，每跳以**自己的文件所在目录**为锚点：

```mermaid
flowchart LR
    P["project/<name>/pipeline.toml"] -->|"assets = &quot;../assets.toml&quot;"| A["project/assets.toml"]
    A -->|"[bundle] path = &quot;../bundle&quot;"| B["bundle/&lt;platform&gt;/"]
```

| 跳 | 声明 | 锚点 | 解析结果（本项目） |
|---|---|---|---|
| materials → manifest | `[materials] manifest` | `pipeline.toml` 所在目录 | `project/offline-paketo/../assets.toml` → `project/assets.toml` |
| assets → bundle | `[bundle] path` | `assets.toml` 所在目录 | `project/../bundle` → `bundle/` |

只有落地后才变绝对路径。因此项目目录可整体搬移，物料清单也可单独搬移。

**两个根，界线明确**：

| 根 | 定义 | 谁相对它解析 |
|---|---|---|
| 配置目录 | `pipeline.toml` 所在目录 | `dockerfile`、`context`、`contexts`、`workdir`、`script` |
| 物料根 | `assets.toml` 所在目录 | `[bundle].path` |
| 仓库根 | `--repo` > `CNB_REPO_ROOT` > 当前目录含 `assets.toml` > 从可执行文件/当前目录向上找标记文件（`assets.lock.toml`、`.git`；`CNB_ROOT_MARKERS` 可覆盖） | 仓库级共享资源：`buildpacks/`、cnb 二进制（`${runtime.repo}`） |

跨项目的共享资源（`bundle/`、`buildpacks/`）只用 `${runtime.bundle}` /
`${runtime.repo}` 引用，不写相对路径。

**路径锚点与 `workdir` 的关系**：`dockerfile`、`context`、`contexts`、`script`
一律锚定 **pipeline 配置文件所在目录**（配置目录），plan 阶段就展开成**绝对路径**
写进 argv；`workdir` 只改变进程
的工作目录（给 shell 脚本用），不会改变上面这些路径的含义。否则
`workdir = "docker"` 会让 `dockerfile = "docker/x.dockerfile"` 变成
`<project>/docker/docker/x.dockerfile`，而校验读的却是 `<project>/docker/x.dockerfile`。

## 2. 执行链路

```mermaid
flowchart LR
    A["pipeline.toml"] -->|"cnb pipeline plan"| B["计划：每个 target 的阶段<br/>占位符已展开、路径已绝对化"]
    B -->|"cnb pipeline run"| C["按 needs 拓扑顺序执行"]
    C --> D["产物：镜像 / 归档 tar + sha256"]
    E["project/assets.lock.toml"] -->|"cnb materials fetch"| F["bundle/&lt;platform&gt;/"]
    F --> C
```

`plan` 与 `run` 是同一套展开逻辑：`run` 等于 `plan` 之后逐条执行。

## 3. target：平台 × 变体 × libc

`[[images.targets]]`（镜像输出矩阵）显式列出每个组合，**不做矩阵展开**：

```toml
[[images.targets]]
id       = "arm64-distroless-gnu"   # 稳定标识：进 tag、归档名、--target
platform = "linux-arm64"
variant  = "distroless"
libc     = "gnu"
```

| 字段 | 作用 |
|---|---|
| `id` | 阶段名后缀（`builder@arm64-distroless-gnu`）、`--target` 取值、镜像 tag 与归档名的派生输入 |
| `platform` | `linux-amd64` / `linux-arm64`；决定 `--platform`、`BUNDLE_ARCH`、`${asset.<id>.path}` |
| `variant` | 选 `[[images.variants]]`，进而选 `docker/variants/<variant>/` 下的 Dockerfile |
| `libc` | `gnu` / `musl`，进 tag 与 `CNB_TARGET_LIBC` |

基础镜像按 `(platform, variant)` 解析：`[[images.upstreams]]` 用 `multi_arch` 区分
「上游是 manifest list」还是「每平台各自的 tag」——上游不保证多架构，
写错会静默拉错架构。

```toml
[[images.upstreams]]
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "…debian:trixie-slim"
linux-arm64 = "…debian:trixie-slim-linuxarm64"

[[images.variants]]
base = "debian"        # 基础镜像名 → ${variant.base}
```

## 4. 步骤与产出

**产出镜像**在 `[[images.outputs]]`（身份 + 配方 + 产物位置 + 依赖），
**步骤**只做执行，每个 kind 一个数组，**表名就是 kind**：

| 表 | 专属字段 | 展开成 |
|---|---|---|
| `[[images.outputs]]` | `command`/`dockerfile`/`context`/`contexts`/`build_args`/`overrides`/`outdir`/`artifact` | `<command> image build`（tag 取 `${output.<id>}`）；声明了 `artifact` 再追加 `<id>.save` 步骤 |
| `[[stages.cnb]]` | `command`/`args` | `<command> <args>`（`args[0]` 是 cnb 子命令） |
| `[[stages.script]]` | `command`/`args` | `sh <command> <args>` |
| `[[stages.shell]]` | `run`/`requires` | `run` 原样执行；`requires` 必须非空，路径存在性由 `check --scope pipeline` 校验 |

```toml
[[images.outputs]]
id          = "builder"
description = "builder 镜像：lifecycle + buildpacks"
command     = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
needs       = ["base", "layout"]
dockerfile  = "docker/variants/${target.variant}/builder.dockerfile"
context     = "."
contexts    = { bundle = "${runtime.bundle}", buildpacks = "${runtime.project}/.build/buildpacks" }
build_args  = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}" }
```

跨 kind 的声明顺序没有语义：执行顺序只由 `needs` 决定。
镜像 id 与步骤名共用一个命名空间，`needs` 引用两者。

| 字段 | 语义 |
|---|---|
| `name` | 阶段名；实际执行名是 `<name>@<target>` |
| `needs` | 前置阶段；执行按拓扑排序，跨 target 也生效 |
| `per_target` | 默认 `true`（每个 target 各跑一次）；`false` 表示全局只跑一次 |
| `workdir` | 命令执行目录（相对配置目录，执行前绝对化） |
| `env` / `timeout` / `continueOnError` | 追加环境变量 / 单阶段超时（默认 10m）/ 失败继续（整体仍 exit 1） |

可执行文件由**阶段显式声明**（`command`，必填）：它是**执行器**，
与 target 描述的目标分离，arm64 目标可以由 amd64 宿主驱动。
`command` 含 `/` 视为路径（相对配置目录），不含 `/` 视为 PATH 上的命令名。

## 5. build_args 与 Dockerfile 的对应

`build_args` 的键集合由 Dockerfile 的 `ARG` 声明决定，plan 阶段校验
（[PRT-004 §5.1.2](protocol/PRT-004-pipeline-protocol.md)）：

| 规则 | 后果 |
|---|---|
| 多传（Dockerfile 无同名 `ARG`） | plan 报错（否则运行时只给 warning 然后静默忽略） |
| 漏传无默认值的 `ARG` | plan 报错（否则构建到一半才失败） |
| 取值为字面量 | plan 报错（A/C 类只能来自占位符） |
| 有默认值的 `ARG` 未传 | 放行（镜像源类参数，默认值只留 Dockerfile 一处） |

按条件追加用 `[[images.outputs.overrides]]`，`match` 命中时按 key 合并：

```toml
[[images.outputs.overrides]]
match      = { variant = "distroless" }
build_args = { PREP_IMAGE = "${variant.prep}" }
```

ENV 侧只校验「引用成立」：`ENV X=${Y}` 的 `Y` 必须是同文件的 `ARG`、先前声明的
`ENV` 或 Docker 内置变量；ARG→ENV 改名必须在协议的 ENV 映射表里登记。

## 6. 占位符

| 命名空间 | 例子 | 来源 |
|---|---|---|
| `${target.*}` | `${target.arch}` `${target.libc}` `${target.container_platform}` | 当前 target |
| `${upstreams.<id>}` | `${upstreams.debian}` | `[[images.upstreams]]`（按 target 平台解析） |
| `${variant.*}` | `${variant.base}` `${variant.prep}` | `[[images.variants]]` |
| `${metadata.name}` | `${metadata.name}` | `[metadata].name` |
| `${image.output_registry}` | `${image.output_registry}` | `[images].output_registry`（全局默认） |
| `${target.output_registry}` | `${target.output_registry}` | 当前 target 的生效值（局部覆盖优先） |
| `${runtime.*}` | `${runtime.repo}` `${runtime.bundle}` `${runtime.host.arch}` | 解析出的根与宿主 |
| `${asset.<id>.*}` | `${asset.uv.version}` `${asset.uv.path}` | 物料清单 |
| `${output.<id>}` | `${output.base}` | `[[images.outputs]]`，协议派生（§六） |
| `${artifact.<id>}` | `${artifact.runtime-pind}` | 归档路径，协议派生（§5.5） |

未知占位符在 plan 阶段直接报错；`cnb pipeline variables <profile> --target <id>`
可查看解析值。

**转义**：`$${...}` → 字面量 `${...}`，`$$` → `$`。shell 阶段里要写 shell 自己的
变量（如 `echo $${HOME}`）必须用转义，否则会被当成 pipeline 占位符。

## 7. 常用命令

```bash
# 只看计划（默认展开全部 target）
cnb pipeline plan project/offline-paketo/pipeline.toml
cnb pipeline plan project/offline-paketo/pipeline.toml --target arm64-debian-gnu

# 执行
cnb pipeline run project/offline-paketo/pipeline.toml --target arm64-debian-gnu

# 只跑某一段（调试用；阶段名带 target 后缀）
cnb pipeline run project/offline-paketo/pipeline.toml \
  --target arm64-debian-gnu --until builder@arm64-debian-gnu
cnb pipeline run project/offline-paketo/pipeline.toml --dry-run

# 静态检查
cnb check --scope pipeline project/offline-paketo
```

## 8. 校验分三层

| 层 | 命令 | 查什么 |
|---|---|---|
| 结构 | `cnb check --scope pipeline` | 字段必填、target/base/variant 引用、stage 类型字段、物料声明/引用、归档名唯一、`needs` 图 |
| 静态 | `cnb check --scope pipeline` | 同上 + 走一遍 plan（build_args/ARG/ENV）+ 路径存在性（context/contexts、script、requires）+ Dockerfile `COPY`/`ADD` 源存在 |
| 物料 | `cnb materials verify` | 归档哈希、解压产物 |

`just check` 覆盖前两层与 lock 结构；`just verify` 校验物料落盘。
COPY 源检查会跳过流水线自己生成的暂存目录（`.build/…`），
因为它们在 plan 时还不存在。

路径存在性走 `plan.Options.ValidatePaths`（只在 check 里打开）：plan 本身要能在
物料未落盘时离线可用；仓库内 `.build/…` 这类流水线自建的暂存目录跳过。

## 9. 改东西去哪

| 想改 | 改哪里 |
|---|---|
| 升物料版本 | `project/assets.toml` 的 `version` |
| 换基础镜像 | `[[images.upstreams]]`（按平台）或 `[[images.variants]]` |
| 加一个构建步骤 | 加一条 `[[stages]]`，用 `needs` 接进依赖图 |
| 调顺序 | 改 `needs`，不要靠移动位置 |
| 加一个平台/变体组合 | 加一条 `[[images.targets]]` |
| 换执行器 | `[stages] host` |

## 10. 约定

1. **物料版本只写在 `project/assets.toml`**，配置里用 `${asset.<id>.version}` 引用。
2. **配置不写 argv**：镜像命令由 `[[images.outputs]]` 展开，不手拼 `podman build`。
3. **不兼容 v1**：`apiVersion` 必须是 `cnb/v2`，v1 解析已删除。
