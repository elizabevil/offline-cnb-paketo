# 镜像域重构（身份、输出路径、跨项目引用）

> 状态：**提案**。不修改代码，先定义协议形态与迁移路径。
> 协议主体见 [PRT-004-pipeline-protocol.md](../design/base/protocol/PRT-004-pipeline-protocol.md)；
> 本文只管**镜像域**（contracts / targets / upstreams / variants 与 stages 的交界）。

## 一、为什么需要

四域结构（`targets` / `materials` / `images` / `stages`）落地后，镜像域暴露出五处问题，
共同点是**同一件事被声明两次**，而且第二份无法校验。

| # | 问题 | 具体表现 |
|---|---|---|
| P1 | 镜像身份写三遍 | `[[images.contracts]].id`、`[[stages.image]].name`、`[[stages.image]].image` 三处同一个字符串；`image` 恒等于 `name` |
| P2 | 说明写两遍 | 契约的 `description` 与 image stage 的 `description` 语义重叠 |
| P3 | 输出三元组写死 | `${output.<id>}` 恒为 `<registry>/<metadata.name>/<id>:<arch>-<variant>-<libc>`；registry 只有全局一个，且名字像"所有镜像的 registry"，实际只作用于输出 |
| P4 | `variants` 一词两义 | `[[images.variants]]`（变体→上游镜像）与 `[stages.image.variants]`（变体→build_args 覆盖）键空间相同、含义不同 |
| P5 | 跨项目只能靠约定 | 生产方与消费方各写一遍归档文件名；改一边另一边不报错，只在加载 tar 时"文件不存在" |

P5 的性质与前四条不同：它是**两个项目之间的重复**，协议此前明确"不做跨项目比较"
（PRT-004 §4.2），于是只剩约定；而约定不可校验，所以要引入显式机制。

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
- 不改 bundle 目录布局本身（`assets.toml` 的 `[bundle].path` 不动）；
- 不动 materials 域。

## 三、方案

### 3.1 契约的输出路径：`outdir` + `artifact`

现状：归档目录由协议写死（`protocol.DirImages = "images"` → `bundle/<platform>/images/`）。
问题：协议一改，所有配置都得跟着改；项目迁移时"哪个目录"也不由配置掌控。

方案：契约显式声明输出目录与文件名。

```toml
[[images.contracts]]
id = "runtime-pind"
outdir   = "${runtime.bundle}/${target.platform}/images"
artifact = "runtime-pind-${target.variant}.tar"
```

解析规则：

1. 先展开占位符；
2. 展开后是绝对路径 → 直接使用；
3. 否则相对**声明该字段的 pipeline.toml 所在目录**解析（导入的契约 → 上游文件所在目录）；
4. `${artifact.<id>}` = ②的绝对目录 + 文件名。

| 东西 | 归谁管 | 项目迁移时 |
|---|---|---|
| bundle 根目录 | `assets.toml` 的 `[bundle].path`（相对清单解析） | 只改清单一行 |
| 归档目录 `images/` | **配置**（契约的 `outdir`） | 不动 |
| 归档文件名 | **配置**（契约的 `artifact`） | 不动 |

取舍：`outdir` 允许绝对路径，协议不再限制归档必须落在 bundle 内——产物可以放到
任意可写位置，代价是协议失去"归档都在 bundle 里"这条保证。

### 3.2 消费方从生产方导入契约：`from`

契约的 `outdir` / `artifact` 只有生产方需要声明；消费方引用同一份产物，
不该再抄一遍文件名。

```toml
# 消费方 offline-paketo-bk
[[images.contracts]]
id   = "runtime-pind"
from = "../offline-paketo/pipeline.toml"
```

导入在解析期完成：读上游 `pipeline.toml`，取出同名契约的 `outdir` / `artifact` /
`name`，合并进本项目的契约集合。

- 相对路径基准 = **声明文件所在目录**（上游文件），保证两侧算出同一绝对路径；
- `from` 与 `outdir` / `artifact` 互斥：不能各说各话；
- 导入是**显式的单向依赖**（像 Go 的 import），不是隐式的跨项目比较，与
  PRT-004 §4.2 不冲突。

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

### 3.5 说明只留 stage

契约的 `description` 删除。说明是"这一步做什么"，属于 stage；契约只管身份
（id / name / outdir / artifact）。

消费方 bk 的 runtime 契约没有 image stage，说明落在加载它的 script stage 上。

### 3.6 `variants` 一词两义：stage 侧改名

`variant` 是 target 的正式维度词（`target.variant`、`[[images.variants]]`），必须保留；
占用它的是 stage 侧的 build_args 覆盖表：

```toml
[stages.image.variant_args.distroless]
build_args = { PREP_IMAGE = "${variant.prep}" }
```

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

[[images.contracts]]
id = "base"

[[images.contracts]]
id = "builder"

[[images.contracts]]
id = "runtime-pind"
outdir   = "${runtime.bundle}/${target.platform}/images"
artifact = "runtime-pind-${target.variant}.tar"

[[stages.image]]
name = "runtime-pind"
needs = ["base"]
description = "生产 runtime-pind sidecar 镜像"
dockerfile = "docker/variants/${target.variant}/runtime-pind.dockerfile"
```

### 4.2 消费方 offline-paketo-bk

```toml
[[images.contracts]]
id = "base"

[[images.contracts]]
id = "builder"

# 消费上游产出的归档：输出路径由上游 pipeline.toml 决定，这里不重复声明
[[images.contracts]]
id   = "runtime-pind"
from = "../offline-paketo/pipeline.toml"

[[images.contracts]]
id   = "runtime-dind"
from = "../offline-paketo/pipeline.toml"

[[stages.script]]
name = "runtime-pind"
needs = ["builder"]
description = "从离线 bundle 加载 managed pind sidecar 镜像"
script = "docker/runtime/load.sh"
args = ["pind", "${artifact.runtime-pind}"]
```

## 五、校验规则

| 规则 | 错误信息（示意） |
|---|---|
| `from` 文件不存在 | `images.contracts[2].from: no such file: ../offline-paketo/pipeline.toml` |
| `from` 解析失败 | `images.contracts[2].from: parse …: line 42: …` |
| 上游无此契约 | `images.contracts[2].id: contract "runtime-pind" not found in … (known: base, builder, …)` |
| 上游契约无 `artifact` | `images.contracts[2]: contract "runtime-pind" declares no artifact upstream` |
| `from` 与 `outdir`/`artifact` 互斥 | `images.contracts[2]: artifact and from are mutually exclusive` |
| 导入环 | `images.contracts[2].from: import cycle (a → b → a)` |
| 同 target 下输出路径重复 | `images.contracts[1]: duplicate output path …/runtime-pind-debian.tar` |
| 同 target 下输出引用重复 | `images.targets[1]: duplicate output reference registry/…:tag` |
| `artifact` 含路径分隔符 | `images.contracts[2].artifact: expect a file name, not a path` |
| `tag` 非法 | `images.targets[1].tag: expect [A-Za-z0-9_.-]{1,128}, no ":"` |
| `registry` 非法 | `images.targets[1].output_registry: expect host[:port][/path], no scheme` |

`outdir` 指向的目录不要求 plan 期存在（run 时创建）。

## 六、连带影响

| 位置 | 改动 |
|---|---|
| `spec/pipeline/types.go` | `Image` 增 `Outdir` / `From`，删 `Description`；`Target` 增 `OutputRegistry` / `Tag`；`Images.Registry` → `OutputRegistry`；`ImageStage.Image` 可选 |
| `spec/pipeline/placeholders.go` | target 维度前缀：`base.` → `upstreams.` |
| `spec/protocol/image.go` | `ArtifactPath(bundleDir, platform, fileName)` → `ArtifactPath(dir, fileName)`；`Parts` 支持自定义 name / tag |
| `spec/protocol/config.go` | 字段路径常量：`images.registry` → `images.output_registry` 等 |
| `spec/protocol/bundle.go` | 删 `DirImages`（目录不再由协议决定） |
| `plan/vars.go` | `${artifact.*}` 按契约解析 outdir；新增 `${image.output_registry}` / `${target.output_registry}` |
| `plan/plan.go` | save 阶段按契约路径写；建目录；`imageRefFor` 用生效三元组 |
| `cli/context.go` | `--registry` 覆盖 `output_registry` |
| `check/` | 契约相关校验（导入、路径冲突、格式） |
| `project/*/pipeline.toml` | 两个项目按 §四 重写 |
| `project/*/tests/images/lib.sh`、`scripts/deliver.sh` | 改问协议 |
| 文档 | PRT-004（§3.4 / §四 / §5.5 / §5.7 / §七）、CFG-007、DES-012、DES-019、DES-005 |

### 破坏性变更

- `${image.registry}` → `${image.output_registry}`；`[images].registry` → `[images].output_registry`
- `${base.<name>}` → `${upstreams.<id>}`
- `[stages.image.variants.<v>]` → `[stages.image.variant_args.<v>]`
- 契约 `description` 字段删除
- 契约 `artifact` 语义不变（文件名），但目录改由 `outdir` 指定；不再写 `artifact` = 不产出归档

## 七、被否的选项

| 选项 | 否的原因 |
|---|---|
| 共享契约文件 `project/runtime-contracts.toml` | 把"规则"变成"数据"，多一个要同步的点；输出路径的唯一声明处应就是生产方的配置 |
| 归档名按 id 派生默认值 | 契约必须显式声明输出路径，不能由规则猜；否则"这个镜像叫什么"仍是隐式的 |
| 契约里写相对 bundle 的完整路径（`images/x.tar`） | 目录是协议布局（现为 `images/`），写进配置等于把协议抄一遍，布局一改所有配置都得改 |
| 消费方直接写绝对路径 | 换机器/换目录即失效；且仍是第二份声明 |
| 跨项目比较（扫描所有项目比对契约） | 成本高、耦合大；显式 `from` 已能覆盖真实需求 |

## 八、待拍板

| # | 问题 | 建议 |
|---|---|---|
| 1 | `outdir` 是否需要项目级默认值（`[images].outdir`）兜底 | 只要契约级；需要默认值时用 `from` 导入上游 |
| 2 | 相对路径基准 = 声明文件所在目录 | 是（导入契约 → 上游目录） |
| 3 | `protocol.DirImages` 删除还是保留为"建议默认值" | 删除；脚手架生成配置时再填具体目录 |
| 4 | 契约 `outdir` 允许绝对路径（产物可落在 bundle 外） | 允许 |
