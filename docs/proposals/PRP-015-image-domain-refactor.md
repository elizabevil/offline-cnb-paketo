# 镜像域重构（身份、输出路径、产物引用）

> 状态：**提案**。不修改代码，先定义协议形态与迁移路径。
> 协议主体见 [PRT-004-pipeline-protocol.md](../design/base/protocol/PRT-004-pipeline-protocol.md)；
> 本文只管**镜像域**（contracts / targets / upstreams / variants 与 stages 的交界）。

## 一、为什么需要

四域结构（`targets` / `materials` / `images` / `stages`）落地后，镜像域暴露出五处问题，
共同点是**同一件事被声明两次**，而且第二份无法校验。

| # | 问题 | 具体表现 |
|---|---|---|
| P1 | 镜像身份写三遍 | `[[images.contracts]].id`、`[[stages.image]].name`、`[[stages.image]].image` 三处同一个字符串；`image` 恒等于 `name` |
| P2 | 契约不自解释 | `[[images.contracts]]` 只有 `id`，接手的人看不出这个镜像是什么、谁产出、产物在哪；说明若写在 stage 上，契约条目单看仍然无信息 |
| P3 | 输出三元组写死 | `${output.<id>}` 恒为 `<registry>/<metadata.name>/<id>:<arch>-<variant>-<libc>`；registry 只有全局一个，且名字像"所有镜像的 registry"，实际只作用于输出 |
| P4 | `variants` 一词两义 | `[[images.variants]]`（变体→上游镜像）与 `[stages.image.variants]`（变体→build_args 覆盖）键空间相同、含义不同 |
| P5 | 跨项目只能靠约定 | 生产方与消费方之间靠"同名、同归档名"的默契；改一边另一边不报错，只在加载 tar 时"文件不存在" |

P5 的性质与前四条不同：它是**两个项目之间的重复**。协议此前明确"不做跨项目比较"
（PRT-004 §4.2），于是只剩约定；而约定不可校验。

### P5 的重复到底有多大

"runtime-pind" 这个名字出现在五处，其中三处是 shell 硬编码：

| # | 位置 | 形式 |
|---|---|---|
| 1 | `project/offline-paketo/pipeline.toml` | `id = "runtime-pind"` + `artifact = "runtime-pind-${target.variant}.tar"` |
| 2 | `project/offline-paketo-bk/pipeline.toml` | 同上（第二份） |
| 3 | `project/offline-paketo/tests/images/lib.sh` | `runtime-$component-$variant.tar` |
| 4 | `project/offline-paketo-bk/tests/images/lib.sh` | 同上 |
| 5 | `project/offline-paketo-bk/scripts/deliver.sh` | 归档路径 + 镜像引用 |

改协议规则时，TOML 会报错，shell 不会——它们会静默按旧规则工作。

## 二、目标与非目标

**目标**

1. 每个事实只声明一次；
2. 跨项目的一致性可**本地校验**，不依赖人工同步；
3. 输出镜像的 registry / 名字 / tag 三部分各自有明确作用域；
4. 归档落盘位置由配置决定，协议不再硬编码目录；
5. shell 侧不再硬编码协议派生值。

**非目标**

- 不引入跨项目比较框架（不做"扫描所有项目互相比对"）；
- 不解析其它项目的配置文件（消费方引用**产物**，不引用上游的配置）；
- 不改 bundle 目录布局本身（`assets.toml` 的 `[bundle].path` 不动）；
- 不动 materials 域。

## 三、方案

### 3.1 镜像段分 outputs / inputs：产出什么、读入什么

角色是**条目**的属性，不是项目的身份：一个项目可以既产出镜像、又读入别处的
归档（offline-paketo-bk 就是：产出 base / builder，读入上游的 runtime 归档）。
所以不用 produced / consumed 这种像"项目身份"的词，改成**产出 / 读入**两段并列：

```toml
# ── 产出：本项目构建的镜像 ────────────────────────────────────────────────
[[images.outputs]]
id          = "base"
description = "基础镜像：证书、locale、工作目录"

[[images.outputs]]
id          = "runtime-pind"
description = "runtime sidecar（pind）：本项目产出"
outdir      = "${runtime.bundle}/${target.platform}/images"   # 可选：产出归档时
artifact    = "runtime-pind-${target.variant}.tar"             # 可选：与 outdir 成对

# ── 读入：别处产出的归档 ──────────────────────────────────────────────────
[[images.inputs]]
id          = "runtime-pind"
description = "上游 offline-paketo 产出的 runtime sidecar（pind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-pind-${target.variant}.tar"
```

| 段 | id 的含义 | 必填 | 可选 | 占位符 |
|---|---|---|---|---|
| `outputs` | 本项目产出的镜像 id | `id`、`description` | `outdir` + `artifact`（成对） | `${output.<id>}`；有归档时另有 `${artifact.<id>}` |
| `inputs` | 读入的归档名 | `id`、`description`、`from` | — | `${artifact.<id>}`（= `from` 的路径） |

**角色怎么确定**——不靠推断，两条都是配置里的显式关系：

| 段 | 确定方式 | 不成立时的错误 |
|---|---|---|
| `outputs` | 有 `[[stages.image]]` 的 `image = <id>` 构建它 | `images.outputs[0]: dead contract: no [[stages.image]] builds it` |
| `inputs` | `from` 指向的文件存在 | `images.inputs[0].from: no such file: …` |

**同一 id 不得同时出现在两段**（一个是本项目的镜像，一个是别处的归档，名字相同
必然混淆）→ 校验报错。

现状问题一并解决：归档目录由协议写死（`protocol.DirImages = "images"`），
协议一改所有配置都得跟着改；现在目录由 `outdir` 决定。

路径解析规则（`outdir` 与 `from` 通用）：

1. 先展开占位符；
2. 展开后是绝对路径 → 直接使用；
3. 否则相对**声明它的 pipeline.toml 所在目录**解析；
4. 产出型的最终路径 = ②的绝对目录 + `artifact` 文件名；引用型 = ②的绝对路径。

| 东西 | 归谁管 | 项目迁移时 |
|---|---|---|
| bundle 根目录 | `assets.toml` 的 `[bundle].path`（相对清单解析） | 只改清单一行 |
| 归档目录 `images/` | **配置**（`outdir`） | 不动 |
| 归档文件名 | **配置**（`artifact`） | 不动 |
| 外部产物路径 | **配置**（`from`） | 不动 |

取舍：`outdir` / `from` 允许绝对路径，协议不再限制归档必须落在 bundle 内——产物可以放到
任意可写位置，代价是协议失去"归档都在 bundle 里"这条保证。

### 3.2 跨项目：引用产物，而不是导入上游配置

消费方要的是"上游产出的那个 tar"，不是"上游配置长什么样"。所以消费方直接引用**文件**：

```toml
# 消费方 offline-paketo-bk
[[images.inputs]]
id          = "runtime-pind"
description = "上游 offline-paketo 产出的 runtime sidecar（pind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-pind-${target.variant}.tar"
```

校验随之变成**可执行的**：

| 检查 | 失败信息 |
|---|---|
| 文件存在 | `images.contracts[2].from: no such file: …/bundle/linux-amd64/images/runtime-pind-debian.tar` |
| 旁有 `.sha256` 时校验和一致 | `images.contracts[2].from: checksum mismatch: …` |
| 与其它契约的产物路径不重复 | `images.contracts[1]: duplicate artifact path …` |

"引用文件"可校验，"引用名字"不可校验——这是本方案与"靠约定"的分界线。
消费方也可以指向别处的产物（交付包、别的机器上的目录），不必是共享 bundle。

### 3.3 输出三元组：registry / 名字 / tag 的作用域

| 部分 | 作用域 | 字段 | 默认 |
|---|---|---|---|
| registry | 全局默认 + target 覆盖 | `[images].output_registry` / `[[images.targets]].output_registry` | `localhost` |
| 镜像名（registry 之后、tag 之前） | 契约 | `[[images.contracts]].name` | `<metadata.name>/<id>` |
| tag | target | `[[images.targets]].tag` | `<arch>-<variant>-<libc>` |

生效式：

```text
<target.output_registry | images.output_registry>/<contract.name | metadata.name/contract.id>:<target.tag | arch-variant-libc>
```

占位符随之调整：

| 旧 | 新 | 维度 |
|---|---|---|
| `${image.registry}` | `${image.output_registry}` | 全局默认 |
| — | `${target.output_registry}` | target（全局阶段禁用） |
| `${base.<name>}` | `${upstreams.<id>}` | target |

**来源 registry 与输出 registry 完全独立**：上游镜像在 `[[images.upstreams]]` 里写
完整地址，协议不加、不改前缀；输出 registry 只影响 `${output.*}`。

### 3.4 stage 的 `image` 字段可省略

`[[stages.image]].image` 是指向契约的外键，但当前恒等于 `name`。改为：

- 省略时用 stage 名当契约 id；
- 需要"stage 名 ≠ 镜像名"时才显式写。

`needs` / `--until` 仍然按 stage 名，`${output.*}` 按契约 id。

### 3.5 契约必须自解释

接手的人先看的是配置本身，不是协议文档。所以契约条目必须能独立读懂：
**这是什么镜像、谁产出、产物在哪**。

```toml
[[images.contracts]]
id          = "runtime-pind"
description = "runtime sidecar（pind）：由上游 offline-paketo 产出"
outdir      = "${runtime.bundle}/${target.platform}/images"
artifact    = "runtime-pind-${target.variant}.tar"
```

- `description` 是**契约的规范说明**（镜像是什么），契约必须有；
- 形态（`outdir`+`artifact` / `from`）说明谁产出：产出型 = 本项目，引用型 = 别处；
- image stage 的 `description` 不再重复镜像是什么（那是契约的职责），只写这一步
  额外做的事；生产方两个项目的 image stage 说明因此删除，避免同一句话两处维护；
- `cnb pipeline plan` 输出 image stage 时展示**契约的** description，接手的人看
  plan 也能知道每个镜像是什么。

契约段的表头注释再补模型说明，避免只看到字段名：

```toml
# ── 镜像契约：身份 + 产物位置 ────────────────────────────────────────────
# outputs = 本项目构建的镜像（[[stages.image]] 按 id 关联）；声明 outdir +
# artifact 表示还产出归档文件。
# inputs  = 别处产出的归档，本项目只读（from 指向的文件必须存在）。
#   ${output.<id>}   该镜像的引用（registry / 名字 / tag 由 images 域决定）
#   ${artifact.<id>} 该镜像的归档文件路径
# inputs 的产物由 [[stages.script]] 等阶段用 ${artifact.<id>} 加载。
```

工具侧也要能自答：`cnb pipeline plan` / `cnb pipeline variables` 输出每个契约的
角色、说明与产物路径（谁构建、产物在哪），接手的人不必先读协议文档。

### 3.6 `variants` 一词两义：stage 侧改名

`variant` 是 target 的正式维度词（`target.variant`、`[[images.variants]]`），必须保留；
占用它的是 stage 侧的 build_args 覆盖表：

```toml
[stages.image.variant_args.distroless]
build_args = { PREP_IMAGE = "${variant.prep}" }
```

### 3.7 构建配方与镜像身份的关系（待拍板）

`[[images.outputs]]` 只声明"这个镜像是什么、产物在哪"，**怎么建**在
`[[stages.image]]`（dockerfile / context / build_args）。两段靠 id 关联，
读 outputs 的人要跳到 stages 才知道这个镜像怎么构建出来——"来源"仍然是隐式的。

三条路：

| 方案 | 做法 | 代价 |
|---|---|---|
| **A 配方并入 outputs** | outputs 增 `dockerfile` / `context` / `build_args` / `needs`；`[[stages.image]]` 取消 | 破坏性大：stage 少一种 kind；`needs` 出现在 outputs（跨类型图边）；镜像天然 per-target，`per_target` 对镜像失去意义 |
| **B 配置里给指针** | outputs 的 description 注明"构建方式见 [[stages.image]] name = \"<id>\"" | 仍要跳到 stages 才看到 dockerfile；指针有效性由"死契约"校验保证（stage 改名 → 无人构建 → 报错），不会静默漂移 |
| **C 工具侧回答** | `cnb check --scope pipeline` / `plan` 输出每个 output 的构建方式、产物路径 | 仍要读两处，但不必猜 |

B 的指针不会静默漂移：`outputs.id` 与 `[[stages.image]].name`（省略 `image` 时）
必须相等，否则校验报"死契约"。因此注释里的名字一旦过期，配置会**报错**而不是
悄悄指错。

### 3.7 shell 侧改为问协议

`lib.sh`（两份）与 `deliver.sh` 里硬编码的归档路径与镜像引用，改用
`cnb pipeline variables` 的输出：

```bash
archive="$("$CNB" pipeline variables "$PROFILE" --target "$target" | awk '/\$\{artifact\.runtime-pind\}/{print $2}')"
```

协议派生值只由协议产出；shell 不再自己复述规则。

## 四、协议形态

### 4.1 生产方 offline-paketo

```toml
[images]
output_registry = "localhost"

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

[[images.upstreams]]
id         = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim"
linux-arm64 = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim-linuxarm64"

[[images.variants]]
id   = "debian"
base = "upstreams.debian"

[[images.outputs]]
id          = "base"
description = "基础镜像：证书、locale、工作目录"

[[images.outputs]]
id          = "builder"
description = "builder 镜像：lifecycle + buildpacks"

[[images.outputs]]
id          = "runtime-pind"
description = "runtime sidecar（pind）：由本项目产出"
outdir      = "${runtime.bundle}/${target.platform}/images"
artifact    = "runtime-pind-${target.variant}.tar"

[[stages.image]]
name = "runtime-pind"
needs = ["base"]
dockerfile = "docker/variants/${target.variant}/runtime-pind.dockerfile"
```

### 4.2 消费方 offline-paketo-bk

```toml
[[images.outputs]]
id          = "base"
description = "基础镜像：证书、locale、工作目录"

[[images.outputs]]
id          = "builder"
description = "bk builder 镜像：lifecycle + buildpacks"

# 消费上游已产出的归档：直接引用产物文件，不重复声明上游的配置
[[images.inputs]]
id          = "runtime-pind"
description = "上游 offline-paketo 产出的 runtime sidecar（pind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-pind-${target.variant}.tar"

[[images.inputs]]
id          = "runtime-dind"
description = "上游 offline-paketo 产出的 runtime sidecar（dind）归档"
from        = "${runtime.bundle}/${target.platform}/images/runtime-dind-${target.variant}.tar"

[[stages.script]]
name = "runtime-pind"
needs = ["builder"]
description = "从离线 bundle 加载 managed pind sidecar 镜像"
script = "docker/runtime/load.sh"
args = ["pind", "${artifact.runtime-pind}"]
```

`${artifact.runtime-pind}` 在消费方展开为 `from` 的绝对路径；生产方展开为
`outdir` + `artifact`。两侧指向同一个文件。

## 五、校验规则

| 规则 | 错误信息（示意） |
|---|---|
| `inputs` 缺 `from` | `images.inputs[0].from: missing` |
| `outputs` 只写了 `outdir` 或只写了 `artifact` | `images.outputs[2].artifact: outdir and artifact must be declared together` |
| 条目缺 `description` | `images.outputs[0].description: missing` |
| `outputs` 没有 image 阶段构建它 | `images.outputs[0]: dead contract: no [[stages.image]] builds it` |
| `from` 指向的文件不存在 | `images.inputs[0].from: no such file: …/runtime-pind-debian.tar` |
| `from` 的校验和不符 | `images.inputs[0].from: checksum mismatch: …` |
| 同 target 下产物路径重复 | `images.outputs[2]: duplicate artifact path …/runtime-pind-debian.tar` |
| 同 target 下输出引用重复 | `images.targets[1]: duplicate output reference registry/…:tag` |
| `artifact` 含路径分隔符 | `images.outputs[2].artifact: expect a file name, not a path` |
| 契约缺 `description` | `images.contracts[2].description: missing` |
| `tag` 非法 | `images.targets[1].tag: expect [A-Za-z0-9_.-]{1,128}, no ":"` |
| `registry` 非法 | `images.targets[1].output_registry: expect host[:port][/path], no scheme` |

产物目录不要求 plan 期存在（run 时创建）；引用型契约的文件存在性检查在
`cnb check --scope pipeline` 打开路径校验时执行。

## 六、连带影响

| 位置 | 改动 |
|---|---|
| `spec/pipeline/types.go` | `Images.Contracts` 拆为 `Outputs` / `Inputs` 两段（各带 `Description` 必填）；`Target` 增 `OutputRegistry` / `Tag`；`Images.Registry` → `OutputRegistry`；`ImageStage.Image` 可选 |
| `spec/pipeline/placeholders.go` | target 维度前缀：`base.` → `upstreams.` |
| `spec/protocol/image.go` | `ArtifactPath(bundleDir, platform, fileName)` → 按契约位置解析；`Parts` 支持自定义 name / tag |
| `spec/protocol/config.go` | 字段路径常量：`images.registry` → `images.output_registry` 等 |
| `spec/protocol/bundle.go` | 删 `DirImages`（目录不再由协议决定） |
| `plan/vars.go` | `${artifact.*}` 按契约解析（产出型 = outdir + artifact；引用型 = from） |
| `plan/plan.go` | save 阶段按契约路径写；建目录；`imageRefFor` 用生效三元组；image stage 展示契约的 description |
| `cli/context.go` | `--registry` 覆盖 `output_registry` |
| `check/` | 契约相关校验（互斥、存在性、校验和、路径冲突、格式） |
| `project/*/pipeline.toml` | 两个项目按 §四 重写 |
| `project/*/tests/images/lib.sh`、`scripts/deliver.sh` | 改问协议 |
| 文档 | PRT-004（§3.4 / §四 / §5.5 / §5.7 / §七）、CFG-007、DES-012、DES-019、DES-005 |

### 破坏性变更

- `${image.registry}` → `${image.output_registry}`；`[images].registry` → `[images].output_registry`
- `${base.<name>}` → `${upstreams.<id>}`
- `[stages.image.variants.<v>]` → `[stages.image.variant_args.<v>]`
- `[[images.contracts]]` 拆为 `[[images.outputs]]` / `[[images.inputs]]`；契约 `description` 必填；image stage 的 description 不再重复镜像说明
- 契约新增 `outdir`（产出型必填）与 `from`（引用型必填），二者互斥

## 七、被否的选项

| 选项 | 否的原因 |
|---|---|
| 共享契约文件 `project/runtime-contracts.toml` | 把"规则"变成"数据"，多一个要同步的点；输出位置的唯一声明处应就是生产方的配置 |
| 消费方 `from` 指向**上游的 pipeline.toml**（解析上游配置取契约） | 消费方要的是产物不是配置；解析别人的配置会把两个项目的配置格式绑死，耦合远大于收益 |
| 归档名按 id 派生默认值 | 契约必须显式声明产物位置，不能由规则猜；否则"这个镜像叫什么"仍是隐式的 |
| 契约里写相对 bundle 的完整路径（`images/x.tar`） | 目录是协议布局（现为 `images/`），写进配置等于把协议抄一遍，布局一改所有配置都得改 |
| 消费方直接写绝对路径 | 换机器/换目录即失效 |
| 跨项目比较（扫描所有项目比对契约） | 成本高、耦合大；引用具体文件已能覆盖真实需求 |
| 契约用单个 `[[images.contracts]]` + `role` 字段区分产出/读入 | 角色要靠字段推断；分段后形态自带角色，少一个可写错的字段 |
| 用 produced / consumed 命名两段 | 像"项目身份"（这个项目是生产方还是消费方），但一个项目两者兼有；outputs / inputs 说的是"我产出什么、我读什么" |
| 契约 `id` 统一表示"镜像在生态里的名字"，靠有无 image stage 区分角色 | 同一 `id` 在两段含义不同，读者要回查 stage 才能确定是谁的镜像 |

## 八、待拍板

| # | 问题 | 建议 |
|---|---|---|
| 1 | `outdir` / `from` 是否需要项目级默认值兜底 | 不需要；每个契约显式写 |
| 2 | 相对路径基准 = 声明文件所在目录 | 是 |
| 3 | `protocol.DirImages` 删除还是保留为"建议默认值" | 删除；脚手架生成配置时再填具体目录 |
| 4 | `outdir` / `from` 允许绝对路径（产物可落在 bundle 外） | 允许 |
| 5 | 引用型契约的文件存在性检查放在哪个 scope | `check --scope pipeline`（随路径校验开关） |
| 6 | 构建配方与镜像身份的关系：A（并入 outputs）/ B（配置指针）/ C（工具回答）/ B+C | 待定，见 §3.7 |
