# pipeline 协议 v2（cnb/v2）

> 状态：**已实施**（`cnb/v2` 是唯一支持版本，v1 解析已删除）。
> 本文是 cnb/v2 的**唯一规范来源**；
> 配置用法见 [CFG-007-pipeline.md](../../config/CFG-007-pipeline.md)，
> 实施步骤见 §八。
> 原 `docker/variants/*/images.toml` 的契约语义并入本文 §四（镜像契约），
> 不再单独维护——避免变体/归档名有两套真源。
> 协议形态的下一版（镜像与步骤合并、产物位置 `outdir`/`from`、输出三元组作用域）
> 见 [PRP-015-pipeline-protocol-shape.md](../../../proposals/PRP-015-pipeline-protocol-shape.md)（提案，未实施）。

## 一、为什么重做

v1 把「平台/变体」写在**名字里**，把「步骤」写成**不可校验的 argv**，把「检查」写成
**没人调用的死代码**。三者叠加，配置早已坏掉却没有门禁发现。

### 1.1 六条缺陷（带证据）

| # | 缺陷 | 证据 |
|---|---|---|
| 1 | **单平台写死** | `spec/profile/types.go:62` `Platform string` 是单值；`Platforms []string` 只存在于 `Asset`（物料维度），项目级没有平台列表 |
| 2 | **没有变体维度** | `grep -rn Variant internal/spec/profile` 零命中。变体靠 stage 名后缀（`base` / `base-distroless` / `builder` / `builder-distroless`）+ `--until` 选择 |
| 3 | **stage 是不可校验的自由 argv** | `offline-paketo` 的 4 个 runtime stage 调用 `just … runtime-pind-bundle`，该 recipe 早在 `5d65f50`（11-30）就被删了，`--set _platform` 的变量名也已过时。`cnb check` 全绿 |
| 4 | **`spec.checks.dockerfiles` 是死代码** | `checks.CheckDockerfiles` 无调用点、`plan.Plan.Dockerfiles` 无消费者。把 `UV_VERSION` 改成 `9.9.9` 再跑 `cnb check` 仍 `0 error(s)` |
| 5 | **层级倒挂：流水线调 just** | `run = ["just", "--set", "_platform", …]`。just 只应做转发，不该成为流水线的依赖；recipe 改名就静默断裂（缺陷 3） |
| 6 | **版本钉在配置里且已漂移** | `[spec.assets]` 钉 lifecycle `0.21.29` / uv `0.13.8` / procfile `5.15.9`，清单是 `0.21.31` / `0.13.10` / `5.15.10`；`bundle/linux-amd64/binaries/uv/` 只有 `0.13.10`，Dockerfile 的 `COPY …/uv/${UV_VERSION}/uv` 展开成 `0.13.8` 必然失败 |

前 4 条互相放大：因为 checks 没接线（4），所以 argv 断裂（3）和版本漂移（6）
都不会被任何门禁发现。

### 1.2 长期痛点清单与 v2 的对策

本仓库最顽固的痛点不是某个 bug，而是**同一份事实被多处解释**——2026-11 至今
378 个提交里，52 个属于「统一 / 收敛 / 归入 / 两处 / 重复 / 单一真源」类。
典型：

```text
refactor(cnb): 物料派生逻辑收回 manifest，避免同一份数据两处解释
refactor(cnb): 镜像引用规范化归入 spec/imagefmt
refactor(cnb): 统一引用拼接规则，去掉未使用的返回值
feat(buildpacks): 变量收敛到官方/工具原生，补齐来源与默认值登记
fix(test): 统一 builder 镜像命名
```

| 长期痛点 | 现状证据 | v2 对策 |
|---|---|---|
| 同一事实多处解释 | variant 有 6 处表达：目录名 / stage 名 / images.toml id / justfile 参数 / runtime-build.sh 变量 / `Entry.Variant` 字段 | variant 由 `[[images.targets]].variant` 唯一派生；`images.toml` 契约并入协议（§四） |
| 命名规则散落 | `runtime-pind` 等命名散在 12 个文件、60 处 | 引用与归档名由协议统一生成（§六） |
| 声明了但不接线 | `CheckDockerfiles` / `project.Compare` / `Entry.Variant` / `Entry.Requires` / `Entry.Tests` 全是死的 | `CheckDockerfiles` 接线到 pipeline scope；`project.Compare` 判定不做、直接删除；其余死字段随 v2 删除 |
| 版本多处钉 | pipeline / assets.toml / assets.lock.toml 三处 | pipeline 禁写版本；清单（`assets.toml`）是版本的**唯一**来源，lock 只固定哈希 |
| 层级倒挂 | pipeline 调 just | stage 不再调 just；脚本由 `[[stages.script]]` 直接执行 |
| 平台写死 | `--platform` 只能切一个 | `[[images.targets]]` 显式列出全部 target |

### 1.3 v1 的第二套协议：`images.toml` 必须并入

`docker/variants/*/images.toml`（schema 2）已经在描述镜像契约：

```toml
[[image]]
id = "runtime-pind-debian"
component = "runtime/pind"
default = true
mode = "produce"                  # 或 "consume"
dockerfile = "runtime-pind.dockerfile"
artifact = "runtime-pind-debian.tar"
requires = ["distroless-static", "busybox-static"]
tests = ["tests/images/runtime-pind-debian.sh"]
```

问题是它和 pipeline.toml **描述同一批东西**（哪些镜像、哪个变体、哪个 Dockerfile），
于是：

- 变体在两处各有一份（images.toml 的目录名 vs pipeline 的 stage 名）
- `project.Compare`（跨项目组件一致性）**无调用点**；v2 的裁决是**不做跨项目比较**
  （两个项目不需要完全一致，见 §4.2），该函数与 `component` 字段一并删除
- `Entry.Variant`（写入不读）、`Entry.Requires`（不校验）、`Entry.Tests`（不消费）、
  `Entry.Artifact`（只用于查重）全是死字段

**v2 的做法**：images.toml 的**契约语义**并入协议，成为 §四 的「镜像契约」段；
`docker/variants/<variant>/` 目录保留（Dockerfile 仍按变体分目录），但
**不再有 images.toml 文件**。变体（`[[images.targets]].variant`）与归档名
（`[[images.outputs]].artifact`）在 pipeline.toml 里各声明一次；`component` / `mode` /
`requires` / `tests` 这些没有消费者的字段不再保留（§4.2、§4.3）。

### 1.4 评审补充：六项必须一并修掉的具体问题

上面六条是「结构性缺陷」。评审又核出六处**会在实现时立刻产生新错误**的地方，
它们不是设计偏好，是必须写进协议才能落地的正确性要求：

| # | 问题 | 证据 | 本文的解法 |
|---|---|---|---|
| A | **base 镜像是 (platform, variant) 的函数，不能只挂在 platform 下** | debian 的 `base.dockerfile` 只有 `ARG BASE_IMAGE`；distroless 的是 `ARG BASE_IMAGE` + `ARG PREP_IMAGE`，且 `BASE_IMAGE` 必须指向 `gcr.io/distroless/base-debian13`（不是平台里的 debian slim）。v1 靠 `base` / `base_distroless` / `prep` 三个平级字段分别绕过 | §3.4：上游地址收敛到 `[images.upstreams.<id>]`，变体只引用名字，`(platform, variant) → base` 成为纯函数 |
| B | **同名产出在不同变体下会撞车** | 现状两套命名并存：镜像 `runtime-pind:amd64-debian`、归档 `runtime-pind-debian.tar`；tag 规则还有三套（`base:amd64-debian` 无 libc / `builder:amd64-debian-gnu` 有 libc / 脚本里 `$ARCH-$VARIANT-$LIBC`） | §六：镜像引用与归档名各一条规则，由协议生成；配置里不出现字面量 |
| C | **缺「产物归档」概念** | runtime sidecar 的真实交付物是 tar + sha256，不是镜像。`scripts/runtime-build.sh` 做 5 件事（查料 / load 上游 / build / save tar / 算 sha256），v1 的 `kind=image` 只能覆盖第 3 件 | §5.5：归档是独立产出（`${artifact.<id>}`），由协议在 stage 成功后自动 save + sha256 |
| D | **arm64 目标下 plan 仍调 amd64 二进制** | `pipeline.toml` 里写死 `${runtime.repo}/script/bin/cnb-linux-amd64`；`pipeline plan --platform linux-arm64` 的输出仍是 amd64 二进制。在真 arm64 宿主上该文件不存在，plan 不可用 | §3.5：引入宿主维度 `${runtime.host.*}`，目标（`${target.*}`）与执行器（`${runtime.host.*}`）分离 |
| E | **同一份 base 事实存了两处** | v1 的 `[spec.project.base]` 与 `[spec.project.prep]` **两张表内容逐字相同**（都是那两条 `trixie-slim` / `trixie-slim-linuxarm64`），却各写一遍 | §3.4：合并为 `[images.upstreams.debian]` 一处；`prep` 变成变体对基础镜像的**引用** |
| H | **Dockerfile ENV 与 ARG 的关系无规则，且存在脏变量** | `ENV` 是 ARG 在运行时作用域的投影，但仓库里没有规则约束它。实测发现两处：① `ARG TARGET_LIBC` → `ENV CNB_TARGET_LIBC` 是**改名**，无处登记；② `CNB_STACK_ID` 已被上游标 deprecated、无消费点、值还是错的（bionic ≠ debian 13） | §5.1.3：ENV 分三类（搬运工 / 镜像固有能力 / 协议契约），四条规则（R1 引用可解析 / R2 只能写 `${ARG}` / R3 改名必须登记 / R4 deprecated 不得写入新镜像）；脏变量与同源脏 LABEL 已删除 |
| G | **pipeline 的 build_args 与 Dockerfile 的 ARG 无对应关系保障** | 实测现状多传 0、致命漏传 0，但改了 Dockerfile 的 ARG 名 pipeline 照传（容器运行时只 warning）。更严重的是同一个镜像源默认值写 7 处（`BP_GO_MIRROR`：`variables.toml` + 4 个 Dockerfile + 2 处 pipeline） | §5.1.2：参数分三类（物料版本 / 镜像源 / 结构性），并给出四条校验规则（多传报错、无默认值漏传报错、B 类不由 pipeline 传、取值必须是推导出来的） |
| F | **base 镜像未区分架构，因为上游不保证 multi-arch** | `swr…/debian:trixie-slim` 与 `…-linuxarm64` 是**两个架构专属 tag**（不是同一 manifest）；`gcr.io/distroless/base-debian13` 才是真 multi-arch。写错平台会静默产出错误架构的镜像 | §3.4：沿用仓库既有的 `multi_arch` 约定（`assets.toml` 的 `procfile` 已在用），`multi_arch = true` 才允许一个值通用；平台缺值 plan 报错 |

另外三处术语/事实纠正：

- **版本来源不是 lock**：v1 的 `spec.assets` 为空时回落到 `manifest.Find(lock, id).Version`，
  而 v1 那个变量名叫 `lock`，实际指向的是**清单 `assets.toml`**——名字本身就是误称。
  v2 里清单是 `ctx.Manifest`（`manifest.Load(manifestPath)`）；`assets.lock.toml`
  是 `ctx.Lock`，只固定 sha256/size。v2 统一叫「清单」（§5.6）。
- **`cnb pipeline profile validate` / `cnb pipeline checks` 实际不存在**
  （`cnb: unknown command`），v1 的 `pipeline.toml` 头部注释在指引不存在的命令。
- **v1 声明的命令 `cnb lint` 也不存在**（`cnb` 没有 `lint` 子命令）。

---

## 二、目标与非目标

**目标**

1. 平台 × 变体 × libc 是**维度**，由 `[[images.targets]]` 显式列出，一次 plan 展开全部 target。
2. stage 之间有**依赖边**，不是线性列表；`--until` 降级为调试糖。
3. 每个 stage **类型化**，静态校验在 plan 阶段就报错。
4. **引用**（镜像 tag、归档路径）由协议生成，下游按名引用，不手拼。
5. 物料只按 **id** 引用，版本唯一来源是清单（`assets.toml`）。
6. 校验与执行**同一套代码路径**，不存在「声明了但不接线」的检查。
7. 镜像契约（§四）单点声明，替代 `images.toml`。

**非目标**

- 不做并行执行、断点续跑、失败重试。
- 不做构建缓存（层缓存仍归 CNB lifecycle）。
- 不引入模板语言/条件表达式，仍是 TOML + 受控占位符。
- 应用打包（s-mart）仍归 bksmartpacker，不进 stage。

---

## 三、协议草案：三个域

### 3.1 顶层

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo-bk"
```

顶层只有三段，各管一件事：

```text
[metadata]    资源身份
[materials]   输入：物料（清单 + 每个平台用哪些）
[images]      镜像：产出坐标 + 上游镜像 + 变体 + 产出 + 读入
[stages]      步骤：纯执行（cnb / script / shell）
```

v1 的 `[project]` 不再存在。它曾把「矩阵（targets）、物料（assets/materials）、
镜像（registry）、执行（host_tool）」四个域塞在同一张表里，而 base/variants
又在顶层——同一个域被拆在四个位置，scope 无法从路径上看出来。

### 3.2 产出矩阵：`[[images.targets]]`

**target 用显式列表声明，不做矩阵展开。** 理由：矩阵是笛卡尔积，一旦出现
「某组合不支持」，笛卡尔积就必须打补丁，反而更复杂。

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

规则：

- `id` 必须显式写，是 target 的稳定标识（tag、归档名、命令参数都用它），
  只含小写字母、数字与连字符；
- `platform` 一律写 `<os>-<arch>`（当前只有 `linux-amd64` / `linux-arm64`）；
  其它写法（`linux/amd64`、裸架构、非 linux）在 Validate 阶段就被拒绝；
- `variant` 必须是某个 `[[images.variants]].id`；变体只支持部分平台时不建
  对应 target 即可——**变体本身没有架构字段**；
- `libc` 必须是 `gnu` / `musl`；
- `output_registry` 覆盖 `[images].output_registry`（该 target 的产出推到哪）；
- `tag` 覆盖默认 tag（`<arch>-<variant>-<libc>`）；
- **没有"默认 target"**：命令要么显式给 `--target`，要么处理全部 target。

命令行的 `--target` 既接受 id，也接受**坐标** `<platform>/<variant>/<libc>`
（脚本只知道坐标时不必知道 id 怎么拼）。

### 3.3 物料：按平台声明

```toml
[materials]
manifest = "../assets.toml"     # 物料清单（版本的唯一来源）

[materials.use]
linux-amd64 = ["lifecycle", "uv"]
linux-arm64 = ["lifecycle", "uv"]
```

规则：

1. `use` 的键是**目标平台**，值是**该平台需要的物料 id**；不提供
   「默认所有平台」；
2. 平台 key 必须是某个 target 用到的平台，否则这组声明永远不生效 → 报错；
3. 物料 id 必须在清单里存在，且该 id 在该平台声明了来源；
4. 声明的 id 必须被阶段或产出引用（`${asset.<id>.*}`），否则是死配置；
5. 某个 target 的平台不在 `use` 里、却引用了 `${asset.<id>.*}` 时，
   plan 展开占位符会报「未知占位符」。

### 3.4 上游镜像与变体

```toml
[[images.upstreams]]
id         = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "…debian:trixie-slim"
linux-arm64 = "…debian:trixie-slim-linuxarm64"

[[images.upstreams]]
id         = "distroless"
multi_arch = true
image      = "gcr.io/distroless/base-debian13"

[[images.variants]]
id   = "debian"
base = "upstreams.debian"

[[images.variants]]
id   = "distroless"
base = "upstreams.distroless"
prep = "upstreams.debian"
```

**上游镜像不保证是 multi-arch**，架构差异必须显式声明：`multi_arch = true`
用 `image`，否则在 `[images.upstreams.platforms]` 里逐平台给值。

变体只声明**用哪个上游**，引用带命名空间（`upstreams.<id>`）：解析器只接受这个
前缀，id 不存在直接报错——不需要注释解释"去哪个表里找"，也不会和镜像地址
（含 `/`）混淆。

同一份事实只存一处：v1 的 `spec.project.base` 与 `spec.project.prep` 两张表
内容逐字相同，却各写一遍——v2 合并为 `[[images.upstreams]]` 一处。

变体声明了却没有任何 target 使用 → 死变体，报错。

### 3.5 宿主维度（执行器与目标分离）

```toml
[images.targets]
# …
```

阶段用的可执行文件由**阶段显式声明**（见 §五），但它的路径通常要拼宿主维度：

```toml
command = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
```

| 占位符 | 含义 |
|---|---|
| `${runtime.host.os}` | 宿主 OS（linux） |
| `${runtime.host.arch}` | 宿主架构（amd64 / arm64） |
| `${runtime.host.platform}` | 宿主平台（linux-amd64） |

`${runtime.host.*}` 描述**执行器**，`${target.*}` 描述**目标**，两者不可混用。

---

## 四、镜像：产出与读入

### 4.1 两种条目，各答一个问题

```toml
# 产出：本项目构建的镜像（身份 + 配方 + 产物位置）
[[images.outputs]]
id          = "runtime-pind"
description = "runtime sidecar（pind）：本项目产出"
command     = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
needs       = ["base"]
dockerfile  = "docker/variants/${target.variant}/runtime-pind.dockerfile"
outdir      = "${runtime.bundle}/${target.platform}/images"
artifact    = "runtime-pind-${target.variant}.tar"
build_args  = { BASE_IMAGE_TAG = "${output.base}" }

# 读入：产物由别处提供，本项目只消费
[[images.inputs]]
id          = "runtime-pind"
description = "上游 offline-paketo 产出的 runtime sidecar（pind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-pind-${target.variant}.tar"
```

| 段 | 回答 | id 的含义 | 占位符 |
|---|---|---|---|
| `outputs` | 这是什么镜像、怎么建、产物在哪、依赖谁 | 本项目产出的镜像 id（执行图节点名） | `${output.<id>}`；有归档时另有 `${artifact.<id>}` |
| `inputs` | 读的是哪个文件 | 被读入产物的名字 | `${artifact.<id>}`（= `from` 的路径） |

**角色是条目的属性，不是项目的身份**：一个项目可以既产出镜像、又读入别处的归档
（offline-paketo-bk 就是）。`outputs` 与 `inputs` 各占一段，形态自带角色；
同一 id 不得同时出现在两段（占位符命名空间共用）。

### 4.2 产出条目：一个条目说完

| 字段 | 必填 | 说明 |
|---|---|---|
| `id` | ✓ | 镜像 id；同时是执行图节点名（与步骤名同一命名空间） |
| `description` | ✓ | 这个镜像是什么（条目必须自解释） |
| `command` | ✓ | 执行构建的可执行文件（见 §五） |
| `dockerfile` | ✓ | Dockerfile 路径，锚在 pipeline.toml 目录 |
| `context` / `contexts` | | 构建上下文 |
| `build_args` | | 公共构建参数 |
| `overrides` | | 条件覆盖（见 §4.3） |
| `outdir` + `artifact` | 成对 | 归档产出的目录与文件名；不写 = 只产出镜像引用 |

`outdir` 与 `artifact` **都是配置**：目录由配置给出（协议不写死
`bundle/<platform>/images/` 这类位置），`artifact` 是文件名（不是路径）。
相对路径锚在 pipeline.toml 目录。

### 4.3 条件覆盖：`match`

配方在不同变体 / 平台下可能不同，用覆盖表达：

```toml
[[images.outputs.overrides]]
match       = { variant = "distroless" }
build_args  = { PREP_IMAGE = "${variant.prep}" }

[[images.outputs.overrides]]
match      = { platform = "linux-arm64" }
dockerfile = "docker/arm64/runtime-pind.dockerfile"
```

- `match` 的键取自 target 的维度：`variant` / `platform` / `libc` / `target`；
  **全部键都匹配**才生效；
- 生效时按 key 合并（`build_args` / `contexts` 合并，其余覆盖）；
- 维度不被容器名锁死：想按平台覆盖就换 `match` 的键，不必再加一张表。

上游镜像侧是**显式逐平台**（`multi_arch` / `platforms`），因为上游镜像本身就是
逐架构的；配方侧用 `match`，因为配方大多平台间共享。

### 4.4 生产方与消费方，且**不做跨项目比较**

协议不扫描其它项目做比对（那会引入跨项目耦合）。消费方通过 `[[images.inputs]]`
**引用具体文件**：

- 引用**文件**可校验（文件存在、旁有 `.sha256` 时校验和一致）；
- 引用**名字**不可校验——所以协议不要求两边"同名"，只要求文件对得上。

---

## 五、协议草案：步骤与产出

### 5.1 三种步骤 kind

| kind | 表 | 做什么 | argv |
|---|---|---|---|
| `cnb` | `[[stages.cnb]]` | 调用 cnb 子命令 | `command` + `args` |
| `script` | `[[stages.script]]` | 执行仓库内脚本 | `sh` + `command` + `args` |
| `shell` | `[[stages.shell]]` | 自由 argv | `run` |

镜像不再是一种 stage：`[[images.outputs]]` 自带配方（见 §四）。

### 5.2 `command`：可执行文件（Kubernetes 语义）

```toml
[[stages.cnb]]
name = "order"
per_target = false
description = "同步 order.toml 里的 buildpack 版本"
command = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
args = ["generate", "buildpack-order", "--dir", "${runtime.repo}/buildpacks/paketo"]
```

- `command` = **可执行文件**（k8s 的 `command` 就是这个位置）；
- 取值两种形态：含 `/` 视为路径（绝对路径，或相对 pipeline.toml 目录）；
  不含 `/` 视为 PATH 上的命令名（plan 期用 `exec.LookPath` 查一次，查不到报错）；
- **必填**：省略就等于把"实际执行什么"藏起来；
- cnb 的子命令是 `args[0]`，由 kind 校验白名单（拼错在 Validate 阶段就报错）。

镜像条目上的 `command` 同义：镜像构建也是跑 cnb。

```toml
[[images.outputs]]
id = "base"
description = "基础镜像：证书、locale、工作目录"
command = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
```

### 5.3 步骤字段

| 字段 | 适用 | 说明 |
|---|---|---|
| `name` | 全部 | 步骤名（执行图节点名，全局唯一） |
| `description` | 全部 | 说明（只做说明） |
| `needs` | 全部 | 前置节点（镜像 id 或步骤名，同一命名空间） |
| `per_target` | 全部 | `false` 表示全局只跑一次（默认每个 target 各跑一次） |
| `workdir` / `env` / `timeout` / `continueOnError` | 全部 | 执行参数 |
| `args` | cnb / script | 参数 |
| `run` / `requires` | shell | 自由 argv / 运行前必须存在的文件 |

### 5.4 执行图：节点命名空间统一

镜像 id 与步骤名共用一个命名空间，`needs` 引用两者：

```toml
[[images.outputs]]
id = "builder"
needs = ["base", "layout"]      # base 是镜像，layout 是步骤
```

重名 → 报错（否则 `needs` 会指错）。依赖成环 → 报错。

镜像天然 per-target（每个 target 一份产物），没有 `per_target`；步骤默认
per-target，`per_target = false` 表示全局只跑一次。

### 5.5 build_args 的粒度：键集合 vs 取值

**键集合**（哪些参数）与**取值**（参数的值）分开：

- 键集合 = Dockerfile 的 `ARG` 声明（唯一事实）；
- 取值 = pipeline 的 `build_args`，且**只能来自占位符**。

字面量取值一律拒绝（`${...}` 之外的值报 "is a literal"），因为字面量会把
"这个值从哪来"变成第二份事实。

### 5.6 build_args 与 Dockerfile ARG 的对应关系

| 情形 | 处理 |
|---|---|
| 传了 Dockerfile 没声明的 ARG | 报错（容器运行时会静默忽略） |
| 声明了 ARG 但没传，且无默认值 | 报错（构建会失败） |
| 声明了 ARG 但没传，有默认值 | 允许（默认值是 Dockerfile 自己的事实） |

### 5.7 Dockerfile ENV 与 ARG 的关系

ENV 是镜像的运行时事实，不接受 pipeline 覆盖；ENV 引用未声明的 ARG 视为
Dockerfile 自身的问题，报错并给出位置。

### 5.8 产出与引用

产出镜像由 `[[images.outputs]]` 声明；下游阶段用 `${output.<id>}` 引用它的
镜像引用。契约式校验：产出条目必须被某个步骤或产出依赖，否则是死条目。

### 5.9 产物归档

声明了 `outdir` + `artifact` 的产出镜像，plan 会自动追加一个
`<id>.save@<target>` 步骤：

```text
cnb image save --cli auto --image ${output.<id>} --archive ${artifact.<id>} --checksum
```

归档是**一等产物**：runtime sidecar 以 tar + sha256 出货，导出必须由 plan
生成，而不是手写脚本。

### 5.10 物料

见 §3.3：只声明「哪个平台用哪些 id」，版本唯一来源是清单。

### 5.11 占位符命名空间

| 命名空间 | 例 | 来源 | 维度 |
|---|---|---|---|
| `${target.*}` | `${target.platform}`、`${target.arch}`、`${target.variant}`、`${target.libc}`、`${target.container_platform}`、`${target.output_registry}` | 当前 target | target |
| `${upstreams.<id>}` | `${upstreams.debian}` | `[[images.upstreams]]`（按平台解析） | target |
| `${variant.*}` | `${variant.base}`、`${variant.prep}` | `[[images.variants]]`（解析 `upstreams.<id>`） | target |
| `${metadata.name}` | `${metadata.name}` | `[metadata].name` | — |
| `${image.output_registry}` | 同名 | `[images].output_registry`（全局默认） | — |
| `${runtime.*}` | `${runtime.repo}`、`${runtime.bundle}`、`${runtime.project}` | 解析出的根（定义见 §5.11.1） | — |
| `${runtime.host.*}` | `${runtime.host.os}`、`${runtime.host.arch}` | 宿主（执行器） | — |
| `${asset.<id>.*}` | `${asset.uv.version}`、`${asset.uv.path}` | 清单 | version 全局；path/image 是 target |
| `${output.<id>}` | `${output.builder}` | `[[images.outputs]]` | target |
| `${artifact.<id>}` | `${artifact.runtime-pind}` | `[[images.outputs]]`（有归档时）/ `[[images.inputs]]` | target |

### 5.11.1 三个 runtime 根的定义

| 占位符 | 是什么 | 怎么定的 |
|---|---|---|
| `${runtime.project}` | pipeline 配置文件所在目录 | 配置文件路径的目录（配置目录锚点的绝对形式） |
| `${runtime.bundle}` | 物料目录 | 清单 `[bundle].path`（相对清单目录解析） |
| `${runtime.repo}` | **仓库根** | 见下 |

**仓库根（`${runtime.repo}`）** 是仓库级共享资源的锚点（`buildpacks/`、
`script/bin/`），解析顺序固定：

1. `--repo <path>`（显式参数）
2. 环境变量 `CNB_REPO_ROOT`
3. 当前工作目录含 `assets.toml` → 该目录即仓库根
4. 从**可执行文件所在目录**向上找标记文件（默认 `assets.lock.toml`、`.git`；
   `CNB_ROOT_MARKERS` 可覆盖标记名）
5. 从**当前工作目录**向上找标记文件

找不到就报错（不猜、不静默回退）。结果是绝对路径。

**界线**：项目内的路径（`dockerfile`、`context`、`contexts`、`workdir`、脚本
`command`）一律锚在**配置目录**；只有仓库级共享资源（buildpacks 源码、cnb
二进制）才用 `${runtime.repo}`。`cnb pipeline variables` 会打印三个根的实际
取值，可直接核对。

**转义**：`$${...}` 输出字面量 `${...}`，`$$` 输出字面量 `$`。

未知占位符在 plan 阶段报错。

---

## 六、引用与归档命名（统一规则）

```text
镜像引用   <registry>/<name>:<tag>            ← registry 来自 target/images，name 默认 <metadata.name>/<id>，tag 默认 <arch>-<variant>-<libc>
归档路径   <outdir>/<artifact>                ← 两者都来自配置
归档校验   同上 + .sha256
```

- **镜像引用完全由协议派生**：配置里不出现 tag 字面量，`${output.<id>}` 是唯一入口；
- **归档名由产出条目声明**（`artifact`），目录由 `outdir` 声明——协议不写死
  位置，改布局不用改协议；
- 来源镜像（`[[images.upstreams]]`）写完整地址，与输出 registry 无关。

## 七、命令面变化

| 命令 | v1 | v2 |
|---|---|---|
| `pipeline plan` | 单 target | 默认展开全部 target；`--target <id>` 单看；`--format json` 保留 |
| `pipeline run` | 线性 + `--from`/`--until` | 拓扑排序执行；`--target` 单选，`--from`/`--until` **保留**为截断调试的糖 |
| `pipeline variables` | 单 target | 默认取第一个 target；`--target <id>` 指定 |
| `check --scope pipeline` | 只校验结构 | 结构校验（§五 类型字段、占位符、`needs`、物料声明/引用、归档名唯一、引用存在性）+ 走一遍 plan（ARG/ENV 规则）+ 路径存在性（context/contexts、script、`requires`）+ Dockerfile `COPY`/`ADD` 源存在 |
| `check --scope images` | 校验 images.toml | 每个 target 变体的 `docker/variants/<v>` 目录存在；**不做跨项目比较**（归档名唯一在 `--scope pipeline` 的 `Validate` 里） |

v1 的 `cnb pipeline profile validate` / `cnb pipeline checks` **实际不存在**
（`cnb: unknown command`），v2 若要提供就真提供。

### 7.1 不兼容 v1（破坏性切换）

**v2 不兼容 v1，不做双版本共存。** 理由：v1 与 v2 的语义差异不是参数级的
（平台维度、变体维度、stage 模型、镜像契约、命名规则全都变了），
双版本共存意味着两套解析、两套校验、两套命名规则同时维护——正是本仓库
最想消灭的病。

切换行为：

| 场景 | 行为 |
|---|---|
| `apiVersion = "cnb/v1"` | **直接报错**，不尝试降级解析；错误信息给出迁移指引（指向本文 §八） |
| `apiVersion = "cnb/v2"` | 走 v2 解析 |
| 缺 `apiVersion` | 报错，提示必须显式声明版本 |
| 未知 `apiVersion` | 报错，列出支持的版本 |

错误信息示例：

```text
pipeline: apiVersion "cnb/v1" is not supported by this build
  → cnb/v2 protocol required (see docs/design/base/protocol/PRT-004-pipeline-protocol.md)
  → migration: platform → [[images.targets]], stage name suffixes → [[images.targets]].variant,
    [[spec.checks.dockerfiles]] → built into [[images.outputs]]
```

### 7.2 v1 → v2 迁移对照

| v1 | v2 |
|---|---|
| `[spec.project].platform`（单值） | `[[images.targets]].platform`（列表，每项一个 target） |
| stage 名后缀 `-distroless` 表达变体 | `[[images.targets]].variant` + `[[images.variants]]` |
| `[spec.project].base` / `.prep` / `.base_distroless` | `[[images.upstreams]]`（按平台区分 + `multi_arch`）+ `[[images.variants]].base = "upstreams.<id>"` |
| `[[spec.stages]].run`（自由 argv） | `[[stages.cnb/script/shell]]` + 该 kind 的专属字段 |
| 线性顺序（`--until` 选择） | `[[stages.<kind>]].needs` 依赖图 |
| `[[spec.checks.dockerfiles]]` | 内建于 `[[images.outputs]]` 的校验 |
| `[[spec.assets.<id>]].version` | 禁写；版本统一来自清单 `${asset.<id>.version}` |
| `[spec.project].assets` / `.registry` / `.host_tool` | `[materials].manifest` / `[images].output_registry` / 阶段的 `command`（可执行文件显式声明） |
| 手拼 tag 字符串 | `${output.<id>}` / `${artifact.<id>}` |
| Dockerfile 里手写镜像源默认值 | 实体只留 Dockerfile 一处，pipeline 不传（§5.1.2 规则 3） |
| Dockerfile ENV 引用无约束 | §5.1.3 四条规则 + ENV 映射表 |
| `docker/variants/*/images.toml` | `[[images.outputs]]` / `[[images.inputs]]`（§四） |

---

## 八、迁移步骤（破坏性，一次切）

1. 新增 `internal/spec/pipeline`（v2 类型）+ `internal/spec/protocol`（引用与归档名规则）
2. 重写 `internal/plan`：target 展开、`needs` 拓扑排序、四类 stage 展开与校验
3. **接线检查**：`dockerfile.CheckSources` 并入 `cnb check --scope pipeline`；
   `project.Compare` 判定不做、删除（§4.2）
4. `pipeline run` 按 target 顺序执行
5. 两个项目的 `pipeline.toml` 改写（按 §九）；删除 `docker/variants/*/images.toml`
6. 删除 `internal/spec/profile` 与 v1 解析；同步 [CFG-007-pipeline.md](../../config/CFG-007-pipeline.md)、
   [DES-012-pipeline.md](../../base/DES-012-pipeline.md)、
   [PRT-003-subproject-contract.md](PRT-003-subproject-contract.md)、
   [GUD-012-just-invocation.md](../../../guides/GUD-012-just-invocation.md)

### 8.1 实施顺序（依赖关系）

```text
① internal/spec/pipeline（v2 类型）      ─┐
② internal/spec/protocol（引用与归档名规则）├─ 可并行
③ internal/plan（target 展开 + 拓扑 + 校验）┘
④ 接线 dockerfile.CheckSources；删除 project.Compare   ← 依赖 ③
⑤ 两个项目的 pipeline.toml 改写                    ← 依赖 ①②③④
⑥ 删除 spec/profile 与 v1 解析                    ← 依赖 ⑤
⑦ Dockerfile 改动（§8.2）                        ← 依赖 ⑤
```

④ 必须在 ⑤ 之前：否则改写后的配置没有校验兜底，等于把 v1 的问题换个格式重犯。

### 8.2 Dockerfile 改动清单

协议规则落到 Dockerfile 上，共两类改动：

| 改动 | 对象 | 原因 |
|---|---|---|
| **去掉默认值** | `ARG BUNDLE_ARCH=linux-amd64` → `ARG BUNDLE_ARCH` | 漏传会静默产出 amd64 镜像（§5.1.2 末） |
| | `ARG TARGET_LIBC=gnu` → `ARG TARGET_LIBC` | 漏传会静默产出 gnu 镜像 |
| **默认值只留一处** | B 类 6 个镜像源 ARG 保留默认值，pipeline 不再传 | 默认值从 7 处降到 2 处（§5.1.2 规则 3） |
| **preimage 统一** | `offline-paketo` 的 `builder.dockerfile` 补齐 B 类 ARG（目前只有 `BP_GO_MIRROR`、`TARGET_LIBC` 两个） | 两个项目的 builder 参数集应对齐 |
| **删除脏变量** | `ENV CNB_STACK_ID=…`（4 个 Dockerfile） | 上游已 deprecated + 无消费点 + 值错误（§5.1.3） |
| **删除脏 LABEL** | `LABEL io.buildpacks.stack.id=…`、`LABEL io.buildpacks.builder.stack=…` | composite 与 stacks 互斥 + 无消费点 + 值错误（§5.1.3） |

`APP_DIR=/app` 保持有默认值（合法：两个变体一致，且漏传不影响正确性）。

### 8.3 不等 v2 也能先做的（建议单独提交）

这四项与协议版本无关，先做能立刻止血：

| # | 动作 | 立刻拦住的问题 |
|---|---|---|
| 1 | 接 `CheckSources` 到 `cnb check --scope pipeline` | uv `0.13.8` 这类「Dockerfile COPY 源不存在」 |
| 3 | 修 `offline-paketo` 的 4 个坏 runtime stage | pipeline 跑到第 4 段必挂 |
| 4 | `offline-paketo` 的 `[spec.assets.*]` 版本改为继承（与 bk 一致） | builder COPY 找不到 uv |

---

## 九、配置示例

两份配置就是事实来源，不在文档里复制全文（复制必漂移）：

| 项目 | 文件 | 角色 |
|---|---|---|
| offline-paketo | [pipeline.toml](../../../../project/offline-paketo/pipeline.toml) | 生产 base / builder / runtime sidecar |
| offline-paketo-bk | [pipeline.toml](../../../../project/offline-paketo-bk/pipeline.toml) | 生产 bk builder，读入上游 runtime 归档 |

结构骨架（与真实文件一致）：

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo"

# 物料：每个平台需要哪些
[materials]
manifest = "../assets.toml"

[materials.use]
linux-amd64 = ["cnb", "fnm", "lifecycle", "uv"]
linux-arm64 = ["cnb", "fnm", "lifecycle", "uv"]

# 镜像：产出矩阵 + 上游 + 变体 + 产出
[images]
output_registry = "localhost"

[[images.targets]]
id       = "amd64-debian-gnu"
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"

[[images.upstreams]]
id         = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "…debian:trixie-slim"

[[images.variants]]
id   = "debian"
base = "upstreams.debian"

[[images.outputs]]
id          = "runtime-pind"
description = "runtime sidecar（pind）：本项目产出"
command     = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
needs       = ["base"]
dockerfile  = "docker/variants/${target.variant}/runtime-pind.dockerfile"
outdir      = "${runtime.bundle}/${target.platform}/images"
artifact    = "runtime-pind-${target.variant}.tar"

# 步骤：纯执行
[[stages.cnb]]
name = "order"
per_target = false
command = "${runtime.repo}/script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
args = ["generate", "buildpack-order", "--dir", "${runtime.repo}/buildpacks/paketo"]
```

`cnb pipeline variables <file> --target <id>` 输出展开后的全部占位符，
可用来核对配置与文档是否一致。

---

## 十、影响清单

| 面 | 影响 |
|---|---|
| 代码 | `spec/profile` → `spec/pipeline`；`plan`、`cli/pipeline_new.go`、`cli/cmd_check.go`；新增 `internal/spec/protocol`；接线 `checks`，删除 `project.Compare` |
| 配置 | 两个 `pipeline.toml` 全量重写；**删除 4 个 `docker/variants/*/images.toml`**；`assets.toml` 不变 |
| 脚本 | `project/offline-paketo/scripts/runtime-build.sh` 已删除（归档逻辑并入协议 §5.5）；`project/offline-paketo-bk/docker/runtime/load.sh` 改为 `[[stages.script]]` |
| 门禁 | `cnb check --scope pipeline` 增加 COPY 源校验；`--scope images` 增加项目内归档名唯一 |
| 文档 | CFG-007 重写、DES-012 重写、PRT-003 §二 recipe 表、GUD-012 命令表 |
| 兼容 | **不兼容 v1**；`apiVersion = "cnb/v1"` 直接报错并给出迁移提示 |

---

## 十一、待拍板

### 11.1 已定

| # | 决策 | 说明 |
|---|---|---|
| 1 | **`--until` 保留** | 降级为调试糖（截断拓扑序）；正常执行语义按 `needs` 拓扑排序 |
| 2 | **基础镜像必须区分架构** | 沿用仓库既有的 `multi_arch` 约定（§3.4）；`multi_arch = true` 才允许一个值通用，平台缺值 plan 报错 |
| 3 | **变体参数差异用条件覆盖** | 公共 build_args + `[[images.outputs.overrides]]`（`match` 条件），按 key 合并（§4.3） |
| 4 | **images.toml 契约并入协议** | §四；实施时删除 4 个 `docker/variants/*/images.toml` |
| 5 | **build_args 与 Dockerfile ARG 必须对应** | §5.1.2：多传报错；无默认值的 ARG 漏传报错；B 类镜像源不再由 pipeline 传（默认值只留 Dockerfile 一处） |
| 6 | **保留 shell 阶段** | 保留，但强制 `requires` 列文件、argv 不允许字面量路径（§5.1） |
| 7 | **target 用显式 `[[images.targets]]` 列表** | 不做矩阵展开（§3.2） |
| 10 | **镜像与步骤合并** | 镜像条目自带身份 + 配方 + 产物位置；`[[stages.image]]` 取消（§四、§5.1） |
| 11 | **可执行文件由阶段显式声明** | `command` = 可执行文件（k8s 语义），必填；cnb 子命令在 `args[0]`（§5.2） |
| 12 | **产物位置由配置声明** | `outdir` + `artifact`；协议不写死目录（§4.2） |
| 13 | **跨项目靠引用文件** | `[[images.inputs]].from` 指向具体文件；不比较项目，不要求同名（§4.4） |
| 8 | **不兼容 v1，破坏性切换** | `apiVersion = "cnb/v1"` 直接报错并给迁移指引；不做双版本共存（§7.1、§7.2） |
| 9 | **ENV 与 ARG 的关系写进协议** | §5.1.3：ENV 是 ARG 的运行时投影；四类规则；改名必须登记；deprecated 变量不得写入新镜像 |

### 11.2 待定

| # | 问题 | 倾向 |
|---|---|---|
| 1 | 未使用的 `[[images.variants]]` / `[[images.upstreams]]` 是否按「声明即引用」报错 | 已补：死变体报错；上游允许被将来引用，暂不强制 |
| 2 | `[[images.inputs]]` 的 `from` 指向的文件不存在时，是报错还是警告 | 报错（引用文件必须存在；bundle 未就绪时用 `check --scope pipeline` 的路径校验开关控制） |

路径存在性（context/contexts、script、`requires`）已由 `check --scope pipeline`
补上（§5.1、§七），不再是待定项。

§8.3 的"四项止血"是 v1→v2 迁移期的临时清单，已在迁移中完成，不再属于待定项。
