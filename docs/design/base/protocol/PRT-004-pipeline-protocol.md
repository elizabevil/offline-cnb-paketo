# pipeline 协议 v2（cnb/v2）

> 状态：**已实施**（`cnb/v2` 是唯一支持版本，v1 解析已删除）。
> 本文是 cnb/v2 的**唯一规范来源**；
> 配置用法见 [CFG-007-pipeline.md](../../config/CFG-007-pipeline.md)，
> 实施步骤见 §八。
> 原 `docker/variants/*/images.toml` 的契约语义并入本文 §四（镜像契约），
> 不再单独维护——避免变体/归档名有两套真源。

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
| 同一事实多处解释 | variant 有 6 处表达：目录名 / stage 名 / images.toml id / justfile 参数 / runtime-build.sh 变量 / `Entry.Variant` 字段 | variant 由 `[[project.targets]].variant` 唯一派生；`images.toml` 契约并入协议（§四） |
| 命名规则散落 | `runtime-pind` 等命名散在 12 个文件、60 处 | 引用与归档名由协议统一生成（§六） |
| 声明了但不接线 | `CheckDockerfiles` / `project.Compare` / `Entry.Variant` / `Entry.Requires` / `Entry.Tests` 全是死的 | `CheckDockerfiles` 接线到 pipeline scope；`project.Compare` 判定不做、直接删除；其余死字段随 v2 删除 |
| 版本多处钉 | pipeline / assets.toml / assets.lock.toml 三处 | pipeline 禁写版本；清单（`assets.toml`）是版本的**唯一**来源，lock 只固定哈希 |
| 层级倒挂 | pipeline 调 just | stage 不再调 just；脚本由 `[[stages.script]]` 直接执行 |
| 平台写死 | `--platform` 只能切一个 | `[[project.targets]]` 显式列出全部 target |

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
**不再有 images.toml 文件**。变体（`[[project.targets]].variant`）与归档名
（`[[images]].artifact`）在 pipeline.toml 里各声明一次；`component` / `mode` /
`requires` / `tests` 这些没有消费者的字段不再保留（§4.2、§4.3）。

### 1.4 评审补充：六项必须一并修掉的具体问题

上面六条是「结构性缺陷」。评审又核出六处**会在实现时立刻产生新错误**的地方，
它们不是设计偏好，是必须写进协议才能落地的正确性要求：

| # | 问题 | 证据 | 本文的解法 |
|---|---|---|---|
| A | **base 镜像是 (platform, variant) 的函数，不能只挂在 platform 下** | debian 的 `base.dockerfile` 只有 `ARG BASE_IMAGE`；distroless 的是 `ARG BASE_IMAGE` + `ARG PREP_IMAGE`，且 `BASE_IMAGE` 必须指向 `gcr.io/distroless/base-debian13`（不是平台里的 debian slim）。v1 靠 `base` / `base_distroless` / `prep` 三个平级字段分别绕过 | §3.4：上游地址收敛到 `[base.<name>]`，变体只引用名字，`(platform, variant) → base` 成为纯函数 |
| B | **同名产出在不同变体下会撞车** | 现状两套命名并存：镜像 `runtime-pind:amd64-debian`、归档 `runtime-pind-debian.tar`；tag 规则还有三套（`base:amd64-debian` 无 libc / `builder:amd64-debian-gnu` 有 libc / 脚本里 `$ARCH-$VARIANT-$LIBC`） | §六：镜像引用与归档名各一条规则，由协议生成；配置里不出现字面量 |
| C | **缺「产物归档」概念** | runtime sidecar 的真实交付物是 tar + sha256，不是镜像。`scripts/runtime-build.sh` 做 5 件事（查料 / load 上游 / build / save tar / 算 sha256），v1 的 `kind=image` 只能覆盖第 3 件 | §5.5：归档是独立产出（`${artifact.<id>}`），由协议在 stage 成功后自动 save + sha256 |
| D | **arm64 目标下 plan 仍调 amd64 二进制** | `pipeline.toml` 里写死 `${runtime.repo}/script/bin/cnb-linux-amd64`；`pipeline plan --platform linux-arm64` 的输出仍是 amd64 二进制。在真 arm64 宿主上该文件不存在，plan 不可用 | §3.5：引入宿主维度 `${runtime.host.*}`，目标（`${target.*}`）与执行器（`${runtime.host.*}`）分离 |
| E | **同一份 base 事实存了两处** | v1 的 `[spec.project.base]` 与 `[spec.project.prep]` **两张表内容逐字相同**（都是那两条 `trixie-slim` / `trixie-slim-linuxarm64`），却各写一遍 | §3.4：合并为 `[base.debian]` 一处；`prep` 变成变体对基础镜像的**引用** |
| H | **Dockerfile ENV 与 ARG 的关系无规则，且存在脏变量** | `ENV` 是 ARG 在运行时作用域的投影，但仓库里没有规则约束它。实测发现两处：① `ARG TARGET_LIBC` → `ENV CNB_TARGET_LIBC` 是**改名**，无处登记；② `CNB_STACK_ID` 已被上游标 deprecated、无消费点、值还是错的（bionic ≠ debian 13） | §5.1.3：ENV 分三类（搬运工 / 镜像固有能力 / 协议契约），四条规则（R1 引用可解析 / R2 只能写 `${ARG}` / R3 改名必须登记 / R4 deprecated 不得写入新镜像）；脏变量与同源脏 LABEL 已删除 |
| G | **pipeline 的 build_args 与 Dockerfile 的 ARG 无对应关系保障** | 实测现状多传 0、致命漏传 0，但改了 Dockerfile 的 ARG 名 pipeline 照传（容器运行时只 warning）。更严重的是同一个镜像源默认值写 7 处（`BP_GO_MIRROR`：`variables.toml` + 4 个 Dockerfile + 2 处 pipeline） | §5.1.2：参数分三类（物料版本 / 镜像源 / 结构性），并给出四条校验规则（多传报错、无默认值漏传报错、B 类不由 pipeline 传、取值必须是推导出来的） |
| F | **base 镜像未区分架构，因为上游不保证 multi-arch** | `swr…/debian:trixie-slim` 与 `…-linuxarm64` 是**两个架构专属 tag**（不是同一 manifest）；`gcr.io/distroless/base-debian13` 才是真 multi-arch。写错平台会静默产出错误架构的镜像 | §3.4：沿用仓库既有的 `multi_arch` 约定（`assets.toml` 的 `procfile` 已在用），`multi_arch = true` 才允许一个值通用；平台缺值 plan 报错 |

另外三处术语/事实纠正：

- **版本来源不是 lock**：v1 的 `spec.assets` 为空时回落到 `manifest.Find(lock, id).Version`，
  而这里的 `lock` 实际是 `ctx.Lock` = **清单 `assets.toml`**（`workspace.go:70`
  `manifest.Load(lockPath)`，`lockPath` 解析到 `assets.toml`）。`assets.lock.toml`
  是 `ctx.LockFile`，只固定 sha256/size。v1 代码里 `"lock default"` 这个来源标注
  本身是误称。v2 统一叫「清单」（§5.6）。
- **`cnb pipeline profile validate` / `cnb pipeline checks` 实际不存在**
  （`cnb: unknown command`），v1 的 `pipeline.toml` 头部注释在指引不存在的命令。
- **v1 声明的命令 `cnb lint` 也不存在**（`cnb` 没有 `lint` 子命令）。

---

## 二、目标与非目标

**目标**

1. 平台 × 变体 × libc 是**维度**，由 `[[project.targets]]` 显式列出，一次 plan 展开全部 target。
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

## 三、协议草案：项目与 target

### 3.1 顶层

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo-bk"
```

### 3.2 项目

```toml
[project]
assets   = "../assets.toml"     # 物料清单（版本的唯一来源）
registry = "localhost"          # 留空时 Validate 补 localhost
host_tool = "…"                 # 可选，执行器二进制（§3.5）
```

### 3.3 target 列表（替换 v1 的单值 platform）

**v2 的 target 用显式列表声明，不做矩阵展开。** 理由：矩阵是笛卡尔积，
一旦出现「某组合不支持」（比如 distroless 变体只支持 gnu libc、
或某平台缺某个上游），笛卡尔积就必须打补丁，反而更复杂。
显式列表没有这个问题——**每个 target 是什么就是什么**。

```toml
[[project.targets]]
id       = "amd64-debian-gnu"
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"

[[project.targets]]
id       = "amd64-distroless-gnu"
platform = "linux-amd64"
variant  = "distroless"
libc     = "gnu"

[[project.targets]]
id       = "arm64-debian-gnu"
platform = "linux-arm64"
variant  = "debian"
libc     = "gnu"

[[project.targets]]
id       = "arm64-distroless-gnu"
platform = "linux-arm64"
variant  = "distroless"
libc     = "gnu"
```

规则：

- `id` 必须显式写，是 target 的稳定标识（tag、归档名、命令参数都用它）。
  不自动生成——自动生成的 id（如 `arm64-distroless-gnu`）在增删 target 时会移位。
- `id` 全局唯一；重名 → plan 报错。
- `platform` 一律写 `<os>-<arch>`（当前只有 `linux-amd64` / `linux-arm64`）；
  其它写法（`linux/amd64`、裸架构、非 linux）在 Validate 阶段就被拒绝，
  容器运行时要求的 `linux/amd64` 只在拼 `--platform` 时由协议转换。
- `variant` 必须有对应的 `[variants.<name>]` 段，否则 plan 报错。
- `libc` 必须是 `gnu` / `musl`。
- **没有"默认 target"**：命令要么显式给 `--target <id>`，要么处理全部 target
  （`pipeline plan/run` 的默认行为）。v1 的 `[[image]].default` 与
  `[[project.targets]].default` 都已删除——没有消费者，写出来就是第二份事实。

### 3.3.1 矩阵糖（后续可选，不在 v2 首版范围）

笛卡尔积展开作为**后续可选糖**：

```toml
[project.matrix]
platforms = ["linux-amd64", "linux-arm64"]
variants  = ["debian", "distroless"]
libc      = ["gnu"]
```

展开规则：平台 × 变体 × libc 的笛卡尔积，target id = `<arch>-<variant>-<libc>`。

v2 首版**不做**：显式列表已能表达全部需求，矩阵反而引入「组合不合法」
的处理成本。若将来 target 数量增长到需要矩阵，再单独提案。

### 3.4 基础镜像：按 (平台, 变体) 声明，且必须区分架构

平台差异（arch 专用 tag）与变体差异（distroless 上游）是**两个正交维度**，
必须分开声明，否则会出现「用 debian slim 当 distroless base」这类错误。

**关键前提：镜像不保证是 multi-arch。** 仓库里同时存在两类上游：

```text
debian slim   swr…/debian:trixie-slim             ← 架构专属 tag（amd64）
               swr…/debian:trixie-slim-linuxarm64   ← 另一个 tag，不是同一 manifest
distroless    gcr.io/distroless/base-debian13      ← 真 multi-arch manifest
```

所以「一个值适用于所有平台」**不能靠假设**，必须显式声明。
v2 沿用仓库既有的 `multi_arch` 约定（`assets.toml` 的 `procfile` 已在用）：

```toml
# ── 基础镜像：按平台声明 ────────────────────────────
# multi_arch = true  → 同一份上游在各平台通用（manifest list）
# multi_arch = false → 各平台用各自的 tag，必须逐平台列出
[base.debian]
multi_arch = false

[base.debian.platforms]
linux-amd64 = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim"
linux-arm64 = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim-linuxarm64"

[base.distroless]
multi_arch = true
image = "gcr.io/distroless/base-debian13"

# ── 变体维度：base 镜像是 (platform, variant) 的函数 ──
[variants.debian]
base = "debian"                     # 名字，不是地址：平台差异在 [base] 里

[variants.distroless]
base = "distroless"                 # distroless 上游与 arch 无关
prep = "debian"                     # prep 阶段仍用平台对应的 debian
```

**规则**：

1. 每个基础镜像在 `[base.<name>]` 下声明一次；`multi_arch = true` 用 `image`，
   否则在 `[base.<name>.platforms]` 里逐平台给值。

   > **为什么是子表**：在 `[base.debian]` 下直接写 `linux-amd64 = "…"` 在 TOML
   > 层完全合法（`${}` 也只是字符串内容，与解析无关），但 Go struct 的字段集是
   > 封闭的，go-toml 对没有对应字段的键只会**忽略**。要让平铺键进 struct，只剩
   > 三条路：手写收键（原 `collectBases`）、依赖 `unstable.Unmarshaler`
   > （该包明确不保证 semver）、或把平台集合写死在 struct 字段里。
   > 子表让 `toml.Unmarshal` 一步到位，代价只是多一行表头。
2. 变体只引用基础镜像的名字（`base = "debian"`），不自己写上游地址。
3. 解析顺序：变体名 → `[base.<name>]` → 若 `multi_arch = true` 取 `image`；
   否则取当前平台的值。**平台缺值 → plan 报错**，不静默回退。
4. 同一份事实只存一处。v1 的 `spec.project.base` 与 `spec.project.prep`
   **两张表内容逐字相同**（都是那两条 trixie-slim），却各写一遍——
   这正是本仓库最顽固的病（§1.2）。v2 合并为 `[base.debian]` 一处。

> v1 的 base 来源对照（v2 全部收敛进 `[base.*]`）：
> `base`（debian 变体用）、`base_distroless`（distroless 变体用）、
> `prep`（distroless 的 prep 阶段用，与 `base` 内容完全相同）、
> 以及 runtime sidecar 的 distroless 变体用的**第四个**值
> `gcr.io/distroless/static-<version>:latest`
> （硬编码在 `scripts/runtime-build.sh:54`）。
>
> 第四个值其实是**物料**：`assets.toml` 的 `distroless-static` 已声明
> `image = 'gcr.io/distroless/static-debian13'`（两个平台同值，即 multi-arch）。
> v2 里它走 `${asset.distroless-static.image}`，不再硬编码
> —— **上游镜像引用也收敛到物料清单**。

#### 3.4.0 `prep` 的语义与扩展路径

`[variants.<name>] prep` 是**变体额外声明的一个中间构建阶段镜像引用**，
对应 distroless base 的 Dockerfile：

```dockerfile
ARG BASE_IMAGE            # ← variants.<v>.base
ARG PREP_IMAGE            # ← variants.<v>.prep
FROM ${PREP_IMAGE} AS prep        # 中间阶段：装 busybox、证书
FROM ${BASE_IMAGE}                # 最终镜像：从 prep 拷贝
COPY --from=prep /bin/busybox /bin/busybox
```

三条边界：

1. **协议只给镜像引用，不描述阶段图。** 中间阶段的个数、顺序、`AS` 名字都属于
   Dockerfile；协议不再造一套 stage 图去和 Dockerfile 对齐（v1 的病之一）。
2. **当前只有一个 `prep`，因为现有 Dockerfile 只有一个中间阶段。** 不预留
   `prep2` / `after` 这类空字段——没有消费点的维度就是配置噪音。
3. **真要多个中间镜像时的扩展路径**（届时一次破坏性切换）：
   `[variants.<v>.images]` 具名表 + `${variant.image.<name>}`，
   `prep` 作为保留名保留语义。注意仍然只声明**镜像引用**，不声明顺序。

「prep 之后」不是协议概念：最终镜像就是 `variants.<v>.base`，
中间阶段之间的先后由 Dockerfile 决定。

### 3.4.1 基础镜像与物料的关系

基础镜像分两类，v2 统一处理：

| 类别 | 例子 | 声明位置 | 是否进 bundle |
|---|---|---|---|
| **上游构建用** | `debian:trixie-slim`、`distroless/base-debian13` | `[base.*]` | 否（构建时拉取） |
| **物料形态的上游** | `distroless-static`（OCI） | `assets.toml` + `${asset.<id>.image}` | 是（已解包到 bundle） |

`${asset.<id>.image}` 取 `assets.toml` 里该物料在当前平台的 OCI image 引用；
`${asset.<id>.version}` 取版本。两者都来自**清单**，pipeline 里不重复写。

### 3.5 宿主工具（新增维度）

v1 的 stage argv 里写死了 `script/bin/cnb-linux-amd64`：

```console
$ cnb pipeline plan … --platform linux-arm64 | grep -o 'cnb-linux-[a-z0-9]*'
script/bin/cnb-linux-amd64        ← 目标 arm64，却调 amd64 二进制
```

在真 arm64 宿主上这个文件不存在，plan 直接不可用。v2 增加宿主维度：

```toml
[project]
host_tool = "script/bin/cnb-${runtime.host.os}-${runtime.host.arch}"
```

占位符：

| 占位符 | 含义 |
|---|---|
| `${runtime.host.os}` | 宿主 OS（linux） |
| `${runtime.host.arch}` | 宿主架构（amd64 / arm64） |
| `${runtime.host.platform}` | 宿主平台（linux-amd64） |

`${runtime.host.*}` 描述**执行器**，`${target.*}` 描述**目标**，两者不可混用。

---

## 四、协议草案：镜像契约（并入 images.toml）

这一节取代 `docker/variants/*/images.toml`。语义逐字保留，位置统一。

```toml
# ── 镜像契约 ────────────────────────────────────────────────
# 每个镜像条目声明：id 与归档名。
# 变体由 `[[project.targets]].variant` 决定，同一条目在每个 variant 下各有一个实例。

[[images]]
id = "base"
# 归档名：空表示只产出镜像引用，不产出归档文件
artifact = ""

[[images]]
id = "builder"

[[images]]
id = "runtime-pind"
artifact = "runtime-pind-${target.variant}.tar"
```

### 4.1 字段语义

| 字段 | v1 来源 | v2 规则 |
|---|---|---|
| `id` | `[[image]].id` | 逻辑镜像 id，**不含变体**（变体在 target 里） |
| `dockerfile` | `[[image]].dockerfile` | **由 stage 声明**（stage 才知道变体目录），images 段不重复 |
| `artifact` | `[[image]].artifact` | 归档文件名，可用 `${target.variant}` |

### 4.2 生产方与消费方，且**不做跨项目比较**

**不声明 `mode`**：一个镜像条目是"本项目生产"还是"从上游加载"，由 stage 结构
决定，写出来就是第二份事实：

| 事实 | 含义 |
|---|---|
| 某个 `[[stages.image]]` 的 `image` 指向它 | 本项目**生产**该镜像；`artifact` 是**输出**归档（协议自动 `save`） |
| 没有任何 image 阶段指向它 | 本项目**消费**它；`artifact` 是**输入**归档（script 阶段用 `${artifact.<id>}` 取得路径并加载） |

**跨项目一致性不做校验**（与 [DES-005](../DES-005-check-command.md) 一致）：
两个项目不需要完全一致，`cnb check` 也不承担组件/变体/归档名的跨项目比对。
v1 的 `project.Compare` 与 `[[images]].component` 因此一并删除——没有
"跨项目比对的键"，也就不需要只为它存在的字段。

跨项目的约定靠**协议派生规则**保证，而不是靠检查：tag 与归档路径由 `internal/spec/protocol`
统一生成（§六），同一 `id` + target 必然同名。所以只要两侧用同一个 `id`，
归档名天然对齐；改了 `id` 会由消费侧 `${artifact.<id>}` 展开失败或加载缺文件
暴露，不需要 `check` 再比一遍。

v2 要解决的是**镜像变体模型**（同一镜像在多平台/多变体下各一个实例）；
"两个项目的声明是否重复"是评估 v2 时顺带发现的问题，不属于本协议的范围。

### 4.3 物料依赖只有一处

v1 的 `[[image]].requires` 是死字段（无消费者）。v2 **不提供**镜像级的 `requires`：
物料依赖由 `[project.materials]` 声明 + `${asset.<id>.*}` 引用表达，两条规则：

1. **引用即声明**：`${asset.<id>.*}` 用到的 id 必须在 `[project.materials]` 里声明，
   否则 plan 阶段报 unknown placeholder。
2. **声明即引用**：`[project.materials]` 里声明的 id 必须至少被一个
   `${asset.<id>.*}` 引用，否则 `Validate` 报错（死配置）。

物料缺料由 `cnb materials verify` 负责，不放进 stage 的前置条件里——
stage 的职责是构建，不是校验收到的物料。

---

## 五、协议草案：stage

### 5.1 stage 类型

**每个 kind 一个数组，表名就是 kind**：字段组由类型承载，配置里不存在
「kind 与字段组不一致」这种非法状态（也没有多余的 `kind` 字段）。

```toml
[[stages.image]]
name       = "base"
needs      = ["order"]
image      = "base"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
```

四类 stage：

| 表 | 专属字段 | 静态校验（当前实现） |
|---|---|---|
| `[[stages.image]]` | `image`（§四 的 id）、`dockerfile`、`context`、`contexts`、`build_args`、`variants` | plan：Dockerfile 可读、`build_args` ↔ `ARG` 规则（§5.1.2）；check：`context`/`contexts` 存在（目录）、每个 `COPY`/`ADD` 源存在（按 context 解析） |
| `[[stages.script]]` | `script`、`args` | plan：args 占位符可展开；check：脚本存在 |
| `[[stages.cnb]]` | `command`、`args` | plan：`command` 在白名单内（见下）、args 占位符可展开 |
| `[[stages.shell]]` | `run`（argv）、`requires`（运行前必须存在的文件） | Validate：`requires` 必须非空；plan：`run` 占位符可展开；check：`requires` 里的路径存在 |

**plan 不 stat 路径，check 才 stat。** plan 要能在物料尚未全部落盘时离线可用
（例如只跑 `just arm64-plan` 看执行计划），所以路径存在性不在 plan 阶段强制；
`check --scope pipeline` 打开 `plan.Options.ValidatePaths` 后统一校验
context/contexts、script、`requires`。流水线自己创建的暂存目录（仓库内
`.build/…` 这类点目录）不在校验范围——它们在 plan 时本来就不存在。

四种表共有的字段：`name`、`description`、`needs`、`per_target`、`workdir`、`env`、
`timeout`、`continueOnError`（§5.3）。跨 kind 的声明顺序**没有语义**，执行顺序
只由 `needs` 决定（§5.2）。

`[[stages.cnb]]` 的 `command` 是**协议白名单**，不是「命令树里存在就算」：
stage 里再调 `cnb pipeline run` 就是自己调自己。当前允许
`generate` / `buildpack` / `materials` / `image` / `check`；
`internal/cli` 有一条测试遍历命令树，保证白名单里的命令真实存在（不会抄出第二份清单）。

> 为什么不是单张 `[[stages]]` + `kind` 字段：那样四种字段组只能塞进同一个 struct
> 并集里，类型上无法表达「kind=image 时只应有 image 字段」。按 kind 分组后，
> TOML 到 struct 一一对应，不需要自定义反序列化。

#### shell（保留，但有约束）

`[[stages.shell]]` **保留**：有些步骤本质是自由命令（拉取上游、解压、跑冒烟），
强行类型化只会引入无意义字段。它的约束是：

1. **必须**用 `requires` 显式列出运行前要存在的文件/目录，否则无法静态判定；
2. `run` 里的 argv **必须**是占位符推导出来的，不允许写字面量路径
   （字面量路径 = 同一事实第二处，见 §5.1.2 规则 4）；
3. 每个 shell stage 都要有对应的 `[[stages.image]]` / `[[stages.script]]` /
   `[[stages.cnb]]` 可替代方案，否则说明它其实不该是 shell。

just 类型的 stage **不提供**（层级倒挂，见缺陷 5）。

### 5.1.1 build_args 的粒度：键集合 vs 取值

一个 stage 会展开成 N 个 target（平台 × 变体 × libc）。`build_args` 分两层：

| 层 | 作用域 | 举例 |
|---|---|---|
| **键集合** | stage 级（写一份） | 这个镜像要传哪些 `--build-arg`：`BASE_IMAGE`、`PREP_IMAGE`… |
| **取值** | target 级（每个 target 一份） | `BASE_IMAGE` 在 arm64/debian 下具体是什么 |

取值天然按 target 求值——占位符里的 `${target.*}` / `${variant.*}` / `${base.*}`
每个 target 都解一次。所以**取值不需要额外机制**。

真正受限的是**键集合**：不同变体的 Dockerfile 要的参数名可能不同。
现状就是这样：

| 变体 | `base.dockerfile` 的 ARG | 需要的键 |
|---|---|---|
| debian | `ARG BASE_IMAGE` | `BASE_IMAGE` |
| distroless | `ARG BASE_IMAGE` + `ARG PREP_IMAGE` | `BASE_IMAGE`、`PREP_IMAGE` |

多传一个 Dockerfile 没声明的 `--build-arg` 会被容器运行时忽略（只是 warning），
但少传就会用 Dockerfile 里的默认值——distroless 的 `PREP_IMAGE` 没有默认值，
漏传直接构建失败。所以键集合必须能按变体区分。

v2 的表达方式：**公共部分 + 按变体覆盖**。

```toml
[[stages.image]]
name     = "base"
image    = "base"
build_args = { BASE_IMAGE = "${variant.base}" }          # 公共部分：所有变体都传

[stages.image.variants.distroless]
build_args = { PREP_IMAGE = "${variant.prep}" }          # 仅 distroless 追加
```

覆盖语义是**按 key 合并**（variant 表里的 key 覆盖同名公共项，其余保留），
不是整表替换。这样一个 stage 仍能覆盖全部 target，不必为变体拆 stage。

### 5.1.2 build_args 与 Dockerfile ARG 的对应关系

`build_args` 的键集合与取值来源都不是自由的：**键集合由 Dockerfile 的 `ARG`
声明决定，取值来源按参数种类区分**。v2 把这条关系写进协议，并在 plan 阶段校验。

#### 三类参数

| 类别 | 例子 | 值的唯一真源 | pipeline | Dockerfile ARG |
|---|---|---|---|---|
| **A 物料版本** | `LIFECYCLE_VERSION`、`UV_VERSION`、`CNB_VERSION` | 清单 `assets.toml` | **必传**，值只能来自 `${asset.<id>.version}` | **无默认值** |
| **B 镜像源 / 工具环境变量** | `BP_GO_MIRROR`、`GOPROXY`、`UV_INDEX_URL`、`UV_PYTHON_INSTALL_MIRROR`、`FNM_NODE_DIST_MIRROR`、`NPM_CONFIG_REGISTRY` | Dockerfile 的 `ARG` 默认值（`variables.toml` 登记归属与文档） | **不传** | **有默认值** |
| **C 结构性参数** | `BASE_IMAGE_TAG`、`BUNDLE_ARCH`、`TARGET_LIBC`、`BUILDPACK_ARCH` | 协议推导（`${output.*}` / `${target.*}` / `${variant.*}`） | **必传**，值只能来自占位符推导 | **无默认值** |

三类在**失败模式**上的区别，正是分类的依据：

```text
A 类漏传 → Dockerfile 无默认值 → 构建直接失败（可见，安全）
B 类漏传 → 用 Dockerfile 默认值 → 正是期望行为（镜像自包含，可独立构建）
C 类漏传 → Dockerfile 无默认值 → 构建直接失败（可见，安全）
```

#### 现状实测

对现有四个 stage 做 `--build-arg` 与 `ARG` 的双向 diff：

| stage | Dockerfile ARG | pipeline 传 | 多传 | 漏传 |
|---|---|---|---|---|
| bk builder (debian) | 22 | 21 | 无 | `APP_DIR`（有默认值 `/app`，合法） |
| bk builder (distroless) | 22 | 21 | 无 | `APP_DIR` |
| bk base (debian) | 1 | 1 | 无 | 无 |
| bk base (distroless) | 2 | 2 | 无 | 无 |

现状**没有多传，也没有致命漏传**。但这份对应关系**没有任何机制保证**——
改了 Dockerfile 的 ARG 名，pipeline 照传，容器运行时只给一句 warning。

#### 真正的病：同一份默认值写 5 处

以 `BP_GO_MIRROR` 为例，同一个 URL 出现在：

```text
buildpacks/paketo/variables.toml:93                        default = "https://mirrors.aliyun.com/golang/"
project/offline-paketo/docker/variants/debian/builder.dockerfile:49     ARG BP_GO_MIRROR=https://…
project/offline-paketo/docker/variants/distroless/builder.dockerfile:49 ARG BP_GO_MIRROR=https://…
project/offline-paketo-bk/docker/variants/debian/builder.dockerfile:36 ARG BP_GO_MIRROR=https://…
project/offline-paketo-bk/docker/variants/distroless/builder.dockerfile:36 ARG BP_GO_MIRROR=https://…
project/offline-paketo-bk/pipeline.toml:106                --build-arg BP_GO_MIRROR=https://…
project/offline-paketo-bk/pipeline.toml:130                --build-arg BP_GO_MIRROR=https://…
```

`UV_INDEX_URL` 等 6 个 B 类变量同样各 7 处。这正是 §1.2 说的「同一份事实多处解释」，
只不过这次的主角从变量名变成了**镜像源默认值**。

#### v2 的四条规则

1. **多传报错**：pipeline 传的每个 `build_args` 键，Dockerfile 必须声明同名 `ARG`，
   否则 plan 阶段报错（现状是容器运行时一句 warning，然后静默用错值）。
2. **无默认值的 ARG 必传**：Dockerfile 声明了但 pipeline 没传的 `ARG`，
   若**无默认值** → plan 阶段报错（漏传必失败，提前到 plan）；
   若**有默认值** → 放行（属于 B 类）。
3. **B 类不由 pipeline 传**：6 个镜像源变量的值只存在于 Dockerfile 的 `ARG` 默认值，
   pipeline 不再重复传。`variables.toml` 保留登记（归属、文档、一致性检查），
   但**实体的默认值只留 Dockerfile 一处**。
4. **取值必须是推导出来的**：A/C 类的 `build_args` 值不允许写字面量
   （版本号、URL、tag 都算），只能来自占位符推导。字面量属于「同一事实第二处」。

规则 3 落地后，B 类变量的默认值从 7 处降到 2 处（两个项目的 builder Dockerfile
各一处；`offline-paketo` 侧只有 `BP_GO_MIRROR` 一个）。

规则 4 需要一个「字面量检测」：判定 `build_args` 的值里是否含占位符。
纯字面量 → 报错并指出应改用哪个占位符。

#### 顺带修正两个「看起来合理的默认值」

`builder.dockerfile` 里这两个 ARG 给了默认值，但它们**必须每个 target 给准**：

```dockerfile
ARG BUNDLE_ARCH=linux-amd64     # ← 应无默认值：每个 target 不同
ARG TARGET_LIBC=gnu             # ← 应无默认值：每个 target 不同
```

给了默认值就意味着「漏传也能构建出 amd64/gnu 的镜像」——在 arm64 上静默产出
错误架构与错误 libc。v2 把它们归入 C 类并去掉默认值（§8.2 列出实施时的
Dockerfile 改动清单）。

#### 与 §5.1.1 的关系

§5.1.1 说「键集合受限、取值按 target 求值」；本节说「键集合由 Dockerfile 决定、
取值来源分三类」。合起来是完整规则：

```text
键集合   = Dockerfile 的 ARG 声明（变体可覆盖）
取值来源 = A 物料版本 → 清单；B 镜像源 → 不传；C 结构性 → 协议推导
校验     = 多传报错；无默认值漏传报错；字面量报错
```

### 5.1.3 Dockerfile ENV 与 ARG 的关系

ENV 与 ARG **不是同类参数**，但有确定的关系：ENV 是 ARG 在**运行时作用域**的投影。

```text
ARG  → 只在 docker build 期间存在，构建结束即消失
ENV  → 写进镜像层，容器运行时有值
```

pipeline 只能通过 `--build-arg` 影响 ARG，**不能直接设 ENV**。所以链路是单向的：

```text
pipeline --build-arg X=Y  →  ARG X  →  ENV X=${X}  →  运行时环境变量 X=Y
```

这条链正是 [DES-009-env-vars.md](../../base/DES-009-env-vars.md) §6.1 三层优先级里的
第 ② 层（builder 镜像 ENV）。因此 **§5.1.2 的三类分类不需要为 ENV 重做一遍**，
ENV 只要校验「引用是否成立」。

#### ENV 的三类

| 类别 | 实例 | 与 ARG 的关系 | pipeline 要不要管 |
|---|---|---|---|
| **① ARG 的搬运工** | `ENV BP_GO_MIRROR=${BP_GO_MIRROR}`、`ENV GOPROXY=${GOPROXY}` 等 7 个 | **同名搬运**：ENV 的值就是 ARG 的值，只是从构建期变成运行时 | **间接管**（ARG 的规则自动适用） |
| **② 镜像固有能力** | `ENV CNB_USER_ID=1000`、`ENV CNB_GROUP_ID=1000`、`ENV PATH="/cnb/lifecycle:${PATH}"` | 无关，固定值 | 不管 |
| **③ 协议契约** | `ENV CNB_STACK_ID=…`（**已废弃**，见下） | 无关 | 不管，但要记 |

#### 四条规则

| # | 规则 | 说明 |
|---|---|---|
| **R1** | **ENV 引用必须可解析** | `ENV X=${Y}` 里的 `Y` 必须是同文件声明过的 `ARG`，或 Docker 内置变量（`PATH` 等）；引用不存在的 ARG → plan 报错 |
| **R2** | **① 类 ENV 只能写 `${ARG}` 形式** | 写字面量 = 同一事实第二处（与 §5.1.2 规则 4 同理） |
| **R3** | **改名必须显式登记** | ARG 名与 ENV 名不同时（如 `TARGET_LIBC` → `CNB_TARGET_LIBC`）必须在协议的 ENV 映射表里登记，不能靠"看一眼 Dockerfile 知道" |
| **R4** | **deprecated 变量不得写入新镜像** | 上游已标记 deprecated 的变量不得再进镜像；要保留必须注明理由 |

#### 现状核查

**改名的一处**（R3 需要登记）：

```dockerfile
ARG TARGET_LIBC=gnu
ENV ... CNB_TARGET_LIBC=${TARGET_LIBC}
```

`TARGET_LIBC` → `CNB_TARGET_LIBC` 是**改名**，不是搬运。其余 6 个 B 类变量都是同名搬运
（`BP_GO_MIRROR` / `GOPROXY` / `UV_INDEX_URL` / `UV_PYTHON_INSTALL_MIRROR` /
`FNM_NODE_DIST_MIRROR` / `NPM_CONFIG_REGISTRY`）。

`CNB_TARGET_LIBC` 是 C 类（结构性参数，每个 target 不同），不属 buildpack 变量表，
但改名关系需要一个登记处 —— 即 R3 的 ENV 映射表。

**废弃的一处**（R4 的对象，已处理）：

```console
$ grep -rn CNB_STACK_ID --include=* . | grep -v docs/
（无消费点）
```

上游证据（`docs/reference/upstream/lifecycle/env-build-v0.21.29.go`）：

```go
var BuildEnvIncludelist = []string{
	"CNB_STACK_ID", // deprecated as of api 0.12.0
	"HOSTNAME", "HOME", "HTTPS_PROXY", ...
```

`CNB_STACK_ID` 已被上游标记 deprecated，且仓库里**没有任何消费点**（buildpack 不读、
bksmartpacker 不读、cnb 工具不读），值还写错了（`io.buildpacks.stacks.bionic`
是 Ubuntu 18.04，我们的 base 是 debian 13 trixie）。已从 4 个 builder Dockerfile 删除。

**同源的脏 LABEL 一并删除**：`LABEL io.buildpacks.stack.id="io.buildpacks.stacks.bionic"`
与 `LABEL io.buildpacks.builder.stack=…`。理由：

1. 我们的 buildpack 是 composite（`buildpack.toml` 里声明 `[[order]]`），
   规范明确 `order` 与 `stacks` **互斥**（`docs/reference/upstream/README.md`），
   声明 stack.id 与之矛盾；
2. 值是错的（bionic ≠ debian 13 trixie）；
3. 仓库里**没有任何工具读这两个 LABEL**（`grep -rn "stack.id|StackID" script/tools/` 零命中）。

stack 信息改由 base 镜像的 `io.buildpacks.base.distro.*` 表达（已是现状）。

#### ENV 映射表

R3 的登记处，随协议维护：

| ARG 名 | ENV 名 | 类别 | 备注 |
|---|---|---|---|
| `TARGET_LIBC` | `CNB_TARGET_LIBC` | C 结构性 | 改名；值来自 `${target.libc}` |

其余 ① 类 ENV 均为同名搬运，无需登记。

### 5.2 依赖图

`needs` 取代隐式顺序：

```toml
[[stages.image]]
name     = "builder"
needs    = ["base"]
image    = "builder"
```

- 执行按拓扑排序
- `needs` 缺失或成环 → plan 阶段报错
- `needs` 指向不存在的 stage → plan 阶段报错

`--until` / `--from` 保留为调试糖（截断拓扑序）。

### 5.3 per_target

每个 stage 默认对**所有 target** 各跑一次。`per_target = false` 表示全局只跑一次
（如物料校验、order 生成）：

```toml
[[stages.cnb]]
name       = "order"
per_target = false
command    = "generate"
args       = ["buildpack-order", "--dir", "${runtime.repo}/buildpacks/paketo", "--order", "${runtime.project}/docker/common/order.toml"]
```

**约束**：全局阶段里**禁止** target 维度的占位符——`${target.*}`、`${base.*}`、
`${variant.*}`、`${output.*}`、`${artifact.*}`，以及 `${asset.<id>.path}` /
`${asset.<id>.image}`（这两个按平台取值）。全局阶段只跑一次，这些值没有确定
答案，`Validate` 直接报错，而不是按第一个 target 静默取值。

`${asset.<id>.version}`、`${project.*}`、`${runtime.*}` 与 target 无关，允许使用。

### 5.4 产出与引用

```toml
[[stages.image]]
name       = "builder"
needs      = ["base"]
image      = "builder"
dockerfile = "docker/variants/${target.variant}/builder.dockerfile"
context    = "."
contexts   = { bundle = "${runtime.bundle}", buildpacks = "${runtime.project}/.build/buildpacks" }
build_args = { BASE_IMAGE_TAG = "${output.base}", LIFECYCLE_VERSION = "${asset.lifecycle.version}" }
```

- `${output.<image-id>}` 解析成该镜像在当前 target 下的完整引用
- `${artifact.<image-id>}` 解析成归档路径 `bundle/<platform>/images/<artifact>`
- 引用与归档名由协议统一生成（§六），不在配置里拼
- `[[stages.image]]` **自动**带上 `--tag ${output.<image>}`：
  下游用 `${output.base}` 当 `BASE_IMAGE_TAG`，不打 tag 就拉不到上游镜像

### 5.5 产物归档（新增概念）

`[[stages.image]]` 只产出镜像引用。**归档**（镜像 → tar + sha256）是独立概念，
因为 runtime sidecar 的真实交付物是 tar 而不是镜像：

```toml
[[stages.image]]
name       = "runtime-pind"
needs      = ["base"]
image      = "runtime-pind"
dockerfile = "docker/variants/${target.variant}/runtime-pind.dockerfile"
context    = "docker/runtime"
contexts   = { bundle = "${runtime.bundle}", runtime = "${runtime.project}/docker/runtime" }
build_args = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}", PODMAN_STATIC_VERSION = "${asset.podman-static.version}" }
```

产出两条：

```text
镜像引用   ${output.runtime-pind}  → <registry>/<project>/runtime-pind:<arch>-<variant>-<libc>
归档+校验  ${artifact.runtime-pind} → bundle/<platform>/images/runtime-pind-<variant>.tar (+ .sha256)
```

归档由协议生成一个独立的 `<stage>.save@<target>` 阶段，在该镜像 stage 之后执行：

```text
cnb image save --cli auto --image ${output.<id>} --archive ${artifact.<id>} --checksum
```

`--checksum` 写 `<archive>.sha256`（sha256sum 格式，`sha256sum -c` 可直接校验）。
v1 的 `scripts/runtime-build.sh` 已删除。

> v1 的 `runtime-build.sh` 做 5 件事，其中只有第 3 件（image build）能被
> `[[stages.image]]` 覆盖：① 检查 bundle 有料 ② distroless 变体先 load 上游
> ③ build ④ save 成 tar ⑤ 算 sha256。①⑤ 由 `[project.materials]` + §5.5 接管，
> ② 是 distroless 变体的 base 装载，归入 `[[stages.image]]` 的前置动作。

### 5.6 物料

```toml
[project.materials]
lifecycle = {}                      # 版本取清单（assets.toml）
uv        = {}
```

- 只声明 id；**禁止**写 `version`（写了直接报错）
- 可用占位符：`${asset.<id>.version}`、`${asset.<id>.path}`、`${asset.<id>.image}`
- **引用即声明**：用了 `${asset.<id>.*}` 却没声明 → plan 报 unknown placeholder
- **声明即引用**：声明了却没有任何 `${asset.<id>.*}` 引用 → `Validate` 报错（死配置）

> **版本来源的准确表述**：v1 的 `spec.assets` 为空时回落到
> `manifest.Find(lock, id).Version`，而这里的 `lock` 实际是
> `ctx.Lock` = **清单 `assets.toml`**（`workspace.go:70` `manifest.Load(lockPath)`，
> `lockPath` 解析到 `assets.toml`）。`assets.lock.toml` 是 `ctx.LockFile`，
> 只固定 sha256/size。v1 代码里 `"lock default"` 这个来源标注本身是误称。
> v2 统一叫「清单」。

### 5.7 占位符命名空间

| 命名空间 | 例 | 来源 |
|---|---|---|
| `${target.*}` | `${target.platform}`、`${target.arch}`、`${target.variant}`、`${target.libc}`、`${target.container_platform}` | 当前 target |
| `${base.*}` | `${base.debian}`、`${base.distroless}` | `[base.<name>]`（§3.4，按平台解析） |
| `${variant.*}` | `${variant.base}`、`${variant.prep}` | `[variants.<v>]` |
| `${project.*}` | `${project.registry}`、`${project.name}` | `[project]` |
| `${runtime.*}` | `${runtime.repo}`、`${runtime.bundle}`、`${runtime.project}` | 解析出的根 |
| `${runtime.host.*}` | `${runtime.host.os}`、`${runtime.host.arch}`、`${runtime.host.platform}` | 宿主（执行器），与 target 分离 |
| `${asset.<id>.*}` | `${asset.uv.version}`、`${asset.distroless-static.image}` | 清单 |
| `${output.<id>}` | `${output.builder}` | 已声明镜像 |
| `${artifact.<id>}` | `${artifact.runtime-pind}` | 已声明镜像的归档 |

**转义**：`$${...}` 输出字面量 `${...}`，`$$` 输出字面量 `$`。
写给 shell / 其它模板工具的原生变量必须走转义，否则会被当成 pipeline 占位符：

```toml
[[stages.shell]]
name = "smoke"
run  = ["sh", "-c", "echo $${HOME} && test -x ${runtime.repo}/script/bin"]
requires = ["script/bin"]
```

上面 `$${HOME}` 进 argv 时是字面 `${HOME}`，`${runtime.repo}` 才是 pipeline 占位符。
转义后的 `${...}` 不计入「全局阶段禁用 target 维度占位符」的判断。

未知占位符在 plan 阶段报错（与 v1 一致）。

---

## 六、引用与归档命名（统一规则）

v1 的 tag 命名有**三套并存**：

```text
offline-paketo/base:${derived.architecture}-debian        # 无 libc
offline-paketo-bk/builder:${derived.architecture}-debian-gnu  # 有 libc
offline-paketo-bk/builder:$ARCH-$VARIANT-$LIBC               # 脚本里又是另一套
```

v2 统一为两条规则：

```text
镜像引用   <registry>/<project>/<image-id>:<arch>-<variant>-<libc>     ← protocol.Image
归档路径   bundle/<platform>/images/<[[images]].artifact 展开值>        ← protocol.ArtifactPath
归档校验   同上 + .sha256                                              ← protocol.ChecksumPath
```

- **镜像引用完全由协议派生**：配置里不出现 tag 字面量，`${output.<id>}` 是唯一入口。
- **归档名由契约声明**（`[[images]].artifact`，只允许 `${target.variant}`），
  协议只负责放它的目录（`bundle/<platform>/images/`）与校验和后缀；
  不再从 image id 反推文件名——同一 id 换前缀、换变体写法都不该改协议代码。

规则带来的后果（都是刻意统一，不是兼容层）：

- base 的 tag 从 `amd64-debian` 变成 `amd64-debian-gnu`（补 libc）
- `runtime-pind` 的 tag 从 `offline-paketo/runtime-pind:amd64-debian`
  变成 `offline-paketo/runtime-pind:amd64-debian-gnu`
- 归档名保持不变（`runtime-pind-debian.tar`），但现在是契约声明 + 协议拼目录

---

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
  → migration: platform → [[project.targets]], stage name suffixes → [[project.targets]].variant,
    [[spec.checks.dockerfiles]] → built into stage kinds
```

### 7.2 v1 → v2 迁移对照

| v1 | v2 |
|---|---|
| `[spec.project].platform`（单值） | `[[project.targets]].platform`（列表，每项一个 target） |
| stage 名后缀 `-distroless` 表达变体 | `[[project.targets]].variant` + `[variants.<name>]` |
| `[spec.project].base` / `.prep` / `.base_distroless` | `[base.<name>]`（按平台区分 + `multi_arch`）+ `[variants.<name>]` 引用 |
| `[[spec.stages]].run`（自由 argv） | `[[stages.<kind>]]` + 该 kind 的专属字段 |
| 线性顺序（`--until` 选择） | `[[stages.<kind>]].needs` 依赖图 |
| `[[spec.checks.dockerfiles]]` | 内建于 `[[stages.image]]` 的校验 |
| `[[spec.assets.<id>]].version` | 禁写；版本统一来自清单 `${asset.<id>.version}` |
| 手拼 tag 字符串 | `${output.<id>}` / `${artifact.<id>}` |
| Dockerfile 里手写镜像源默认值 | 实体只留 Dockerfile 一处，pipeline 不传（§5.1.2 规则 3） |
| Dockerfile ENV 引用无约束 | §5.1.3 四条规则 + ENV 映射表 |
| `docker/variants/*/images.toml` | `[[images]]` 契约段（§四） |

---

## 八、迁移步骤（破坏性，一次切）

1. 新增 `internal/spec/pipeline`（v2 类型）+ `internal/spec/protocol`（引用与归档名规则）
2. 重写 `internal/plan`：target 展开、`needs` 拓扑排序、四类 stage 展开与校验
3. **接线检查**：`checks.CheckDockerfiles` 并入 `cnb check --scope pipeline`；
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
④ 接线 checks.CheckDockerfiles；删除 project.Compare   ← 依赖 ③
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
| 1 | 接 `CheckDockerfiles` 到 `cnb check --scope pipeline` | uv `0.13.8` 这类「Dockerfile COPY 源不存在」 |
| 3 | 修 `offline-paketo` 的 4 个坏 runtime stage | pipeline 跑到第 4 段必挂 |
| 4 | `offline-paketo` 的 `[spec.assets.*]` 版本改为继承（与 bk 一致） | builder COPY 找不到 uv |

---

## 九、改写示例

### 9.1 offline-paketo-bk（生产 base/builder，消费 runtime）

```toml
apiVersion = "cnb/v2"
kind = "Pipeline"

[metadata]
name = "offline-paketo-bk"

[project]
assets = "../assets.toml"
registry = "localhost"

# ── targets（显式列出，不做矩阵展开）──
[[project.targets]]
id = "amd64-debian-gnu"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"

[[project.targets]]
id = "amd64-distroless-gnu"
platform = "linux-amd64"
variant = "distroless"
libc = "gnu"

[[project.targets]]
id = "arm64-debian-gnu"
platform = "linux-arm64"
variant = "debian"
libc = "gnu"

[[project.targets]]
id = "arm64-distroless-gnu"
platform = "linux-arm64"
variant = "distroless"
libc = "gnu"

# ── 基础镜像（按平台区分；上游不保证 multi-arch）──
[base.debian]
multi_arch = false

[base.debian.platforms]
linux-amd64 = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim"
linux-arm64 = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim-linuxarm64"

[base.distroless]
multi_arch = true
image = "gcr.io/distroless/base-debian13"

# ── 变体只引用基础镜像的名字 ──
[variants.debian]
base = "debian"
[variants.distroless]
base = "distroless"
prep = "debian"

[project.assets]
lifecycle = {}
uv = {}
fnm = {}
cnb = {}
procfile = {}

# ── 镜像契约（并入原 images.toml）──
[[images]]
id = "base"

[[images]]
id = "builder"

[[images]]
id = "runtime-pind"
artifact = "runtime-pind-${target.variant}.tar"

[[images]]
id = "runtime-dind"
artifact = "runtime-dind-${target.variant}.tar"

# ── stages ──
[[stages.cnb]]
name       = "order"
per_target = false
command    = "generate"
args       = ["buildpack-order", "--dir", "${runtime.repo}/buildpacks/paketo", "--order", "${runtime.project}/docker/common/order.toml"]

[[stages.image]]
name       = "base"
needs      = ["order"]
image      = "base"
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
context    = "."
build_args = { BASE_IMAGE = "${variant.base}" }

[stages.image.variants.distroless]
build_args = { PREP_IMAGE = "${variant.prep}" }

[[stages.image]]
name       = "builder"
needs      = ["base"]
image      = "builder"
dockerfile = "docker/variants/${target.variant}/builder.dockerfile"
context    = "."
contexts   = { bundle = "${runtime.bundle}", buildpacks = "${runtime.project}/.build/buildpacks", shell = "${runtime.repo}/buildpacks/paketo/common" }
build_args = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}", LIFECYCLE_VERSION = "${asset.lifecycle.version}", UV_VERSION = "${asset.uv.version}" }
```

要点：4 个镜像 stage 收成 2 个（base / builder）；runtime 由 consume 契约声明，
加载动作由 `[[stages.script]]` 表达（见 §9.2）。

> **变体参数差异怎么表达**：debian 与 distroless 的 `base.dockerfile` 参数集不同
> （debian 只要 `BASE_IMAGE`；distroless 要 `BASE_IMAGE` + `PREP_IMAGE`），
> 且两者的 `BASE_IMAGE` 取值不同（平台 debian slim vs distroless 上游）。
> v2 用「按变体覆盖」表达（见 §5.1.1）：一个 stage 覆盖全部 target，
> 变体差异写在 `[stages.image.variants.<name>]` 子表里。
> 不采用「每个变体一个 stage」——那会让依赖图多出无意义的边，
> 且 `output.base` 会在两个 stage 间产生歧义。

### 9.2 offline-paketo（生产 runtime sidecar）

```toml
[[stages.image]]
name       = "runtime-pind"
needs      = ["base"]
image      = "runtime-pind"
dockerfile = "docker/variants/${target.variant}/runtime-pind.dockerfile"
context    = "docker/runtime"
contexts   = { bundle = "${runtime.bundle}", runtime = "${runtime.project}/docker/runtime" }
build_args = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}", PODMAN_STATIC_VERSION = "${asset.podman-static.version}" }
```

产出镜像引用 + 归档（§5.5）。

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
| 3 | **变体参数差异用「按变体覆盖」** | 公共 build_args + `[stages.image.variants.<name>]` 追加，按 key 合并（§5.1.1） |
| 4 | **images.toml 契约并入协议** | §四；实施时删除 4 个 `docker/variants/*/images.toml` |
| 5 | **build_args 与 Dockerfile ARG 必须对应** | §5.1.2：多传报错；无默认值的 ARG 漏传报错；B 类镜像源不再由 pipeline 传（默认值只留 Dockerfile 一处） |
| 6 | **保留 shell 阶段** | 保留，但强制 `requires` 列文件、argv 不允许字面量路径（§5.1） |
| 7 | **target 用显式 `[[project.targets]]` 列表** | v2 首版不做矩阵展开；矩阵作为后续可选糖（§3.3、§3.3.1） |
| 8 | **不兼容 v1，破坏性切换** | `apiVersion = "cnb/v1"` 直接报错并给迁移指引；不做双版本共存（§7.1、§7.2） |
| 9 | **ENV 与 ARG 的关系写进协议** | §5.1.3：ENV 是 ARG 的运行时投影；四类规则；改名必须登记；deprecated 变量不得写入新镜像 |

### 11.2 待定

| # | 问题 | 倾向 |
|---|---|---|
| 1 | **未使用的 `[variants.x]` / `[base.x]`** 是否按「声明即引用」报错（对齐 `[project.materials]` 的规则） | 补：声明了却没有任何 target/variant 引用 = 死配置 |

路径存在性（context/contexts、script、`requires`）已由 `check --scope pipeline`
补上（§5.1、§七），不再是待定项。

§8.3 的"四项止血"是 v1→v2 迁移期的临时清单，已在迁移中完成，不再属于待定项。
