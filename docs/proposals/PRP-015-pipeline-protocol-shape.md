# pipeline 协议形态（域 · 产物 · 步骤）

> 状态：**提案**。不修改代码，先定协议形态与迁移路径。
> 当前协议见 [PRT-004-pipeline-protocol.md](../design/base/protocol/PRT-004-pipeline-protocol.md)；
> 本文给出的是它的下一版形态与理由。

> **一条前提**：协议文档只是**描述**，真正决定行为的是 cnb 的代码。凡是使用方
> 需要知道的"实际会发生什么"，必须出现在**配置**或**工具输出**里，不能只写在
> 文档里——文档不构成约束，"协议规定如此"对使用方没有意义。

## 一、为什么重看整个协议

起因是镜像域的两次返工：`[[images.contracts]]` 说不清是什么 → 补说明 → 还不清
"怎么构建" → 想并进 stage → 发现 `[[stages.image]]` 也要改。逐处修补越改越乱，
说明问题不在某一段的措辞，而在**协议把一个实体拆成了两段**。

于是回头把协议的每个构件过一遍，问三个问题：

1. 它回答的是哪一个问题？
2. 同一个问题在别处是否又被回答了一遍？
3. 它的字段是否都属于它自己？

## 二、协议构件审计（当前形态）

| 顶层 | 内容 | 回答什么 | 问题 |
|---|---|---|---|
| `apiVersion` / `kind` | 信封 | — | 无 |
| `[metadata].name` | 资源名 | 项目叫什么 | 兼作镜像路径段 |
| `[materials].manifest` | 清单路径 | 物料从哪读 | 无 |
| `[materials.use]` | 平台 → 物料 id | 哪些平台用哪些物料 | 无 |
| `[images].output_registry` | 输出仓库前缀 | 推去哪 | 全局/局部未分 |
| `[[images.targets]]` | 平台×变体×libc | 在哪些组合上产出 | 与 `images` 同段但层次不同 |
| `[[images.upstreams]]` | 来源镜像地址 | 构建时拉什么 | 无 |
| `[[images.variants]]` | 变体 → 上游 | 变体的基础镜像 | 与 stage 侧 `variant_args` 一词两义 |
| `[[images.contracts]]` | 镜像身份 + 产物位置 | 产出/读入什么 | **配方不在这里**（在 stage） |
| `[stages].host` | 执行器路径 | 谁执行 | 无 |
| `[[stages.image]]` | 配方 + 图边 | 怎么构建 | **身份三写**（id / name / image）；`per_target` 对镜像无意义 |
| `[[stages.cnb/script/shell]]` | 纯执行步骤 | 跑什么 | 无 |

## 三、六个结构问题

| # | 问题 | 证据 |
|---|---|---|
| S1 | **镜像被拆成两段**：身份在 contracts，配方在 stages.image | 读 `contracts` 不知道怎么建；读 `stages.image` 不知道产出什么 |
| S2 | **身份三写** | `contracts.id` / `stages.image.name` / `stages.image.image` 恒等 |
| S3 | **变体一词两义** | `images.variants`（变体→上游）与 `stages.image.variant_args`（变体→构建参数）键空间相同 |
| S4 | **输入输出不对称** | 输入有 `materials`（物料）、`upstreams`（来源镜像）；输出有 contracts；而"读入别处的归档"无处安放，被挤进 contracts |
| S5 | **stage kind 不对称** | image kind 同时是"步骤"和"产物声明"，另三种只承担步骤；`per_target` 只对非镜像有意义 |
| S6 | **命名不统一** | `metadata.name` 兼作镜像路径段；`image.registry` vs `images.registry`；产物引用 `${output.*}` 与 `${artifact.*}` 共用 id 空间但语义不同 |

## 四、v3 形态

原则：**一个实体一段，一个事实一处**。镜像不再拆成"契约 + 阶段"，而是**镜像条目
自带身份、配方与产物位置**；步骤只做执行。

```text
[metadata]      资源身份
[materials]     输入：物料（清单 + 每平台用哪些）
[images]        镜像域
  output_registry          输出仓库前缀（全局默认）
  [[images.targets]]       产出矩阵：平台 × 变体 × libc
  [[images.upstreams]]     输入：来源镜像
  [[images.variants]]      变体维度：绑上游镜像
  [[images.outputs]]       产出：镜像身份 + 配方 + 产物位置 + 图边
  [[images.inputs]]        读入：别处产出的镜像归档
[stages]        步骤：纯执行（cnb / script / shell）
```

### 4.1 产出：镜像条目自带配方

```toml
[[images.outputs]]
id          = "base"
description = "基础镜像：证书、locale、工作目录"
needs       = ["order"]
dockerfile  = "docker/variants/${target.variant}/base.dockerfile"
context     = "."
build_args  = { BASE_IMAGE = "${variant.base}" }

# 条件覆盖：只对 distroless 变体的 target 追加参数
[[images.outputs.overrides]]
match      = { variant = "distroless" }
build_args = { PREP_IMAGE = "${variant.prep}" }

[[images.outputs]]
id          = "runtime-pind"
description = "runtime sidecar（pind）：本项目产出"
outdir      = "${runtime.bundle}/${target.platform}/images"
artifact    = "runtime-pind-${target.variant}.tar"
dockerfile  = "docker/variants/${target.variant}/runtime-pind.dockerfile"
```

- `id` + `description`：**这个镜像是什么**
- `dockerfile` / `context` / `contexts` / `build_args`：**怎么构建**
- `outdir` + `artifact`：**产物落在哪**（可选；不写 = 只产出镜像引用）
- `needs`：**依赖谁**（镜像 id 或步骤名，同一命名空间）
- `overrides`：**在什么条件下改配方**（条件 + 要覆盖的字段）

覆盖条件用 `match` 表表达，维度不被容器名锁死：

```toml
[[images.outputs.overrides]]
match      = { variant = "distroless" }        # 按变体
build_args = { PREP_IMAGE = "${variant.prep}" }

[[images.outputs.overrides]]
match      = { platform = "linux-arm64" }       # 按平台
build_args = { EXTRA = "1" }
```

`match` 的键取自 target 的维度（`variant` / `platform` / `libc` / `target`），
**全部键都匹配**才生效；生效时按 key 合并（`build_args` / `contexts` 合并，其余覆盖）。

架构差异同样用覆盖表达——上游镜像侧是**显式逐平台**（`multi_arch` 或
`platforms`，因为上游镜像本身就是逐架构的），产物配方侧是**按平台匹配**
（配方大多平台间共享，差异用覆盖补）：

```toml
[[images.outputs]]
id = "runtime-pind"
dockerfile = "docker/variants/${target.variant}/runtime-pind.dockerfile"
build_args = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}" }

# arm64 的配方不同（换 dockerfile、补参数）
[[images.outputs.overrides]]
match      = { platform = "linux-arm64" }
dockerfile = "docker/arm64/runtime-pind.dockerfile"
build_args = { EXTRA_FLAG = "1" }
```

为什么不用 `[images.outputs.variant_args.<v>]` 这类按变体分表的写法：

| 问题 | 条件覆盖的答案 |
|---|---|
| 名字意义不明（"args" 是哪类 args？） | 行内自带 `match` + 具体字段（`build_args`），自解释 |
| 后续加别的信息 | 行里可加任何可覆盖字段，不必再加一张表 |
| 维度被容器名锁死 | `match` 换成 `platform` / `target` 即可，容器不变 |

### 4.2 读入：别处的镜像归档

```toml
[[images.inputs]]
id          = "runtime-pind"
description = "上游 offline-paketo 产出的 runtime sidecar（pind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-pind-${target.variant}.tar"
```

`from` 指向的文件必须存在（可带 `.sha256` 校验）——**引用文件可校验，引用名字不可校验**。

### 4.3 步骤只剩执行；可执行文件由 kind 决定

四类阶段的**可执行文件来源各不相同**，协议写死，配置里不声明"用哪个工具"：

| 阶段 kind | argv[0] | 来源 |
|---|---|---|
| `image`（镜像） | cnb 二进制 | 协议规则 |
| `cnb`（子命令） | cnb 二进制 | 协议规则 |
| `script` | `sh <script>` | 协议规则 |
| `shell` | `run[0]` | 用户指定 |

对应 Kubernetes 的做法：Pod spec 里没有"用哪个工具"的概念——**镜像提供
entrypoint**，`command` 只在需要覆盖时才出现。这里 **stage kind 提供默认可执行
文件**，`command` 字段留给"需要覆盖"的情况。

cnb 二进制的路径由协议规则给出（相对仓库根）：

```text
script/bin/cnb-${runtime.host.os}-${runtime.host.arch}
```

**可执行文件由阶段显式声明**，字段名与语义照 Kubernetes：`command` = 可执行文件，
`args` = 参数。cnb 的子命令合入 `args[0]`（由 kind 校验白名单）。

```toml
[[stages.cnb]]
name    = "order"
command = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
args    = ["generate", "buildpack-order", "--dir", "${runtime.repo}/buildpacks/paketo"]
```

`command` 的取值有两种形态（k8s 同款：带斜杠是路径，不带是 PATH 上的命令）：

| 形态 | 例子 | 解析 |
|---|---|---|
| 路径（含 `/`） | `${runtime.repo}/script/bin/cnb-linux-amd64`、`docker/runtime/load.sh` | 绝对路径直接用；相对路径**锚在 pipeline.toml 目录** |
| PATH 命令名（不含 `/`） | `cnb`、`podman` | 运行时按 PATH 查找；plan 期用 `exec.LookPath` 查一次，查不到直接报错 |

- 必填：省略就等于把"实际执行什么"重新藏起来；
- 仓库根相对路径走 `${runtime.repo}`，**不新造路径锚点**；
- 镜像阶段同样要写（它执行的也是 cnb），协议在其后拼 `image build …`：

```toml
[[images.outputs]]
id      = "base"
command = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
```

这样"实际执行什么"在使用方的配置里一眼可见，也不再需要"协议规则"来解释
（协议只是描述，行为由 cnb 的代码决定）。

各 kind 的 `command` 含义一致（都是可执行文件），差别只在协议在其后拼什么：

| kind | argv |
|---|---|
| `cnb` | `command` + `args`（`args[0]` 是 cnb 子命令，白名单校验） |
| 镜像（`images.outputs`） | `command` + `image build …`（协议拼） |
| `script` | `sh` + `command` + `args`（`command` 是脚本路径，锚在 pipeline.toml 目录） |
| `shell` | `run`（用户全权 argv，不经 command） |

使用方还可以从**工具输出**复核：

| 看得见的方式 | 内容 |
|---|---|
| `cnb pipeline plan` 的输出 | 每个阶段的完整 argv（展开后的绝对路径），像 `kubectl describe` 显示解析后的 command |
| `cnb pipeline variables` 的输出 | 展开后的占位符与来源 |

`[[stages.cnb]]` 的 `command` 是 **cnb 的子命令**（白名单校验）：

```toml
[[stages.cnb]]
name = "order"
per_target = false
description = "同步 order.toml 里的 buildpack 版本"
command = "generate"
args = ["buildpack-order", "--dir", "${runtime.repo}/buildpacks/paketo"]

[[stages.script]]
name = "runtime-pind"
needs = ["builder"]
description = "从离线 bundle 加载 managed pind sidecar 镜像"
script = "docker/runtime/load.sh"
args = ["pind", "${artifact.runtime-pind}"]
```

### 4.4 变体维度：只在上游绑定这一处

```toml
[[images.variants]]
id   = "distroless"
base = "upstreams.distroless"
prep = "upstreams.debian"
```

变体相关的**构建参数**用条件覆盖表达（`[[images.outputs.overrides]]`），
不再有第二处叫 "variants" 的表。

### 4.5 产出矩阵

```toml
[[images.targets]]
id       = "amd64-debian-gnu"
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"

[[images.targets]]
id              = "arm64-distroless-gnu"
platform        = "linux-arm64"
variant         = "distroless"
libc            = "gnu"
output_registry = "registry.example.com:5000"   # 可选：覆盖全局
tag             = "arm64-distroless"             # 可选：默认 <arch>-<variant>-<libc>
```

## 五、命名空间与执行图

| 命名空间 | 成员 | 用途 |
|---|---|---|
| 图节点 | `images.outputs[].id` + `stages.*.name` | `needs` 的引用目标；`--from/--until` 的定位键；**统一、互斥、重名报错** |
| 产物 | `images.outputs[].id` + `images.inputs[].id` | `${output.*}` / `${artifact.*}` 的引用目标；**同一 id 不得既是产出又是读入** |

执行语义：

- **可执行文件由 kind 决定**：image / cnb 用 cnb 二进制；script 用 `sh <script>`；
  shell 用 `run[0]`。配置里没有"用哪个工具"这一项；
- **镜像**天然 per-target（每个 target 一份产物），不再有 `per_target`；
- **步骤**默认 per-target，`per_target = false` 表示全局只跑一次；
- 全局步骤里禁止 target 维度占位符（现状不变）；
- 产出归档的镜像自动追加一个 `<id>.save@<target>` 步骤（现状不变）。

## 六、占位符

| 命名空间 | 例 | 来源 | 维度 |
|---|---|---|---|
| `${target.*}` | `${target.platform}`、`${target.arch}`、`${target.variant}`、`${target.libc}`、`${target.container_platform}` | 当前 target | target |
| `${upstreams.<id>}` | `${upstreams.debian}` | `images.upstreams`（按平台解析） | target |
| `${variant.*}` | `${variant.base}`、`${variant.prep}` | `images.variants`（解析 `upstreams.<id>`） | target |
| `${metadata.name}` | `${metadata.name}` | `[metadata].name` | — |
| `${image.output_registry}` | 同名 | `[images].output_registry`（全局默认） | — |
| `${target.output_registry}` | 同名 | 当前 target 的生效值 | target |
| `${runtime.*}` | `${runtime.repo}`、`${runtime.bundle}`、`${runtime.project}` | 解析出的根（仓库根相对路径走 `${runtime.repo}`） | — |
| `${runtime.host.*}` | `${runtime.host.os}`、`${runtime.host.arch}`、`${runtime.host.platform}` | 宿主（执行器所在机器）——用于拼各阶段声明的 `command` |
| `${asset.<id>.*}` | `${asset.uv.version}`、`${asset.uv.path}` | 清单 | version 全局；path/image 是 target |
| `${output.<id>}` | `${output.builder}` | `images.outputs` | target |
| `${artifact.<id>}` | `${artifact.runtime-pind}` | `images.outputs`（有归档时）/ `images.inputs` | target |

## 七、校验规则

| 规则 | 错误信息（示意） |
|---|---|
| `images.outputs` 缺 `description` | `images.outputs[0].description: missing` |
| `images.outputs` 缺 `dockerfile` | `images.outputs[0].dockerfile: missing` |
| cnb / 镜像阶段缺 `command` | `stages.cnb[0].command: missing` / `images.outputs[0].command: missing` |
| `command` 是 PATH 命令名但找不到 | `stages.cnb[0].command: "cnb" not found in PATH` |
| cnb 的 `args[0]` 不是已知子命令 | `stages.cnb[0].args[0]: unknown cnb command "genrate" (known: buildpack-order, buildpack, generate, …)` |
| `outdir` 与 `artifact` 未成对 | `images.outputs[2].artifact: outdir and artifact must be declared together` |
| `artifact` 含路径分隔符 | `images.outputs[2].artifact: expect a file name, not a path` |
| `images.inputs` 缺 `from` | `images.inputs[0].from: missing` |
| `from` 文件不存在 | `images.inputs[0].from: no such file: …/runtime-pind-debian.tar` |
| `from` 的校验和不符 | `images.inputs[0].from: checksum mismatch: …` |
| 同一 id 既是产出又是读入 | `images.inputs[0].id: "runtime-pind" is also produced by this project` |
| 图节点重名（镜像 id 与步骤名） | `images.outputs[1].id: duplicate node name "base"` |
| `needs` 指向不存在的节点 | `images.outputs[1].needs: node "ghost" not found (known: base, builder, layout, order)` |
| 依赖成环 | `images.outputs[1].needs: dependency cycle: base → builder → base` |
| `overrides.match` 的键不是合法维度 | `images.outputs[0].overrides[0].match: unknown key "arch" (known: libc, platform, target, variant)` |
| `overrides.match` 的值不存在 | `images.outputs[0].overrides[0].match: unknown variant "ghost"` |
| 同 target 下产物路径重复 | `images.outputs[2]: duplicate artifact path …/runtime-pind-debian.tar` |
| 同 target 下输出引用重复 | `images.targets[1]: duplicate output reference registry/…:tag` |
| `tag` 非法 | `images.targets[1].tag: expect [A-Za-z0-9_.-]{1,128}, no ":"` |
| `output_registry` 非法 | `images.targets[1].output_registry: expect host[:port][/path], no scheme` |

## 八、迁移（v2 → v3，一次破坏性切换）

| v2 | v3 |
|---|---|
| `[[images.contracts]]`（id/description/artifact） | `[[images.outputs]]`（id/description/配方/outdir+artifact） |
| — | `[[images.inputs]]`（id/description/from） |
| `[[stages.image]]`（name/image/dockerfile/…） | 并入 `[[images.outputs]]`（id/dockerfile/…）；`image` 字段消失 |
| `[stages.image.variants.<v>]` | `[[images.outputs.overrides]]`（带 `when` 条件） |
| `[[images.variants]]` | 不变 |
| `[[images.upstreams]]` | 不变 |
| `[[images.targets]]` | 不变（新增 `output_registry` / `tag` 可选） |
| `[images].registry` | `[images].output_registry` |
| `[stages].host` | **删除**；改为每个 cnb / 镜像阶段显式声明 `command`（可执行文件） |
| `${base.<name>}` | `${upstreams.<id>}` |
| `${image.registry}` | `${image.output_registry}`（全局）/ `${target.output_registry}`（生效值） |
| `${project.name}` | `${metadata.name}` |
| `[[stages.image]].per_target` | 删除（镜像恒 per-target） |
| `protocol.DirImages`（`bundle/<platform>/images/`） | 删除；目录由 `outdir` 决定 |
| `protocol.ArtifactPath(bundle, platform, name)` | 按契约位置解析 |

连带实现改动：`spec/pipeline`（类型与校验）、`spec/protocol`（引用与归档命名）、
`plan`（节点图、target 展开、save 步骤生成）、`exec`（执行顺序不变，节点来源变）、
`check`（新的校验类）、`cli`（`--registry` → `output_registry`）。

## 九、被否的选项

| 选项 | 否的原因 |
|---|---|
| 保留 `[[stages.image]]`，只给 `images.outputs` 加"构建方式见…"的指针 | 身份仍三写；两段仍需互相找；`per_target` 对镜像仍是噪音 |
| 契约用单个 `[[images.contracts]]` + `role` 字段区分产出/读入 | 角色要靠字段推断；分段后形态自带角色 |
| 用 produced / consumed 命名两段 | 像"项目身份"，但一个项目两者兼有；outputs / inputs 说的是"我产出什么、我读什么" |
| 消费方 `from` 指向生产方的 pipeline.toml（解析上游配置） | 消费方要的是产物不是配置；解析别人的配置会绑死格式 |
| 归档名按 id 派生默认值 | 产物位置必须显式声明，不能由规则猜 |
| 契约里写相对 bundle 的完整路径（`images/x.tar`） | 目录是协议布局，写进配置等于把协议抄一遍 |
| 共享契约文件 `project/runtime-contracts.toml` | 把"规则"变成"数据"，多一个要同步的点 |
| 跨项目比较（扫描所有项目比对契约） | 成本高、耦合大；引用具体文件已能覆盖真实需求 |
| 顶层 `[tools].cnb` 工具声明 | stage kind 名（`cnb`）已说明用哪个工具；但"实际执行哪个二进制"仍需在使用方看得见的地方出现——若选 B（本提案第 9 条）则保留该字段 |
| 每个阶段加 `bin` 字段指定可执行文件 | 当前零消费点；真要覆盖时再加（k8s 的 `command` 覆盖 entrypoint 就是那个位置） |
| 协议里写死 `script/bin/cnb-${runtime.host.os}-${runtime.host.arch}` | 协议不写死文件系统路径：它把仓库根变成第二个路径锚点（协议自己的规则是"路径锚在 pipeline.toml 目录"），使用方也看不见；改为由阶段显式声明 `binary` |
| 二进制路径由运行时推导（当前可执行文件） | 仍属隐藏：使用方在配置里看不到实际执行什么；显式声明才看得见 |

## 十、待拍板

| # | 问题 | 建议 |
|---|---|---|
| 1 | 镜像条目与步骤合并（`[[stages.image]]` 取消） | 合并 |
| 2 | `outputs` / `inputs` 两段命名 | 保持 |
| 3 | `outdir` / `from` 允许绝对路径 | 允许 |
| 4 | `from` 的文件存在性检查放在哪 | `check --scope pipeline`（随路径校验开关） |
| 5 | `output_registry` 全局默认 + target 覆盖 | 保持 |
| 6 | `tag` 放 target（默认 arch-variant-libc），契约不覆盖 | 保持 |
| 7 | 镜像 id 与步骤名同一命名空间（`needs` 统一引用） | 同一命名空间，重名报错 |
| 8 | 条件覆盖用 `when` 表（维度不锁死）而不是按变体分表 | `when` |
| 9 | `binary` 必填还是可省略 | **必填**（显式优先）；省略会让实际执行什么重新变成隐藏的 |
| 10 | `plan` 输出必须打出实际 argv | 是（使用方靠它复核实际执行了什么） |
| 11 | cnb 子命令怎么表达 | **合入 `args[0]`**：`command` 专管可执行文件（k8s 语义），kind 校验 `args[0]` 是已知子命令 |
