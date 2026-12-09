# pipeline 协议 v2（cnb/v2）

> 状态：**提案**，未实施。替代 [CFG-007-pipeline.md](../design/config/CFG-007-pipeline.md) 描述的 cnb/v1。
> 触发：现有 `pipeline.toml` 已经跟不上实际逻辑——平台/变体是写死的，stage 是
> 不可校验的 argv，checks 是死代码，配置里的版本与 lock 已经漂移。

## 一、为什么要重做

| # | 缺陷 | 证据 |
|---|---|---|
| 1 | **单平台写死** | `spec/profile/types.go:62` `Platform string` 是单值；`Platforms []string` 只存在于 `Asset`（物料维度），项目级没有平台列表。一条命令只能跑一个架构，多架构要外层循环 |
| 2 | **没有变体维度** | `grep -rn Variant internal/spec/profile` 零命中。变体靠 stage 名后缀（`base` / `base-distroless` / `builder` / `builder-distroless`）+ `--until` 选择，4 个镜像的 argv 90% 重复 |
| 3 | **stage 是不可校验的自由 argv** | `offline-paketo` 的 4 个 runtime stage 调用 `just … runtime-pind-bundle`，该 recipe 早在 `5d65f50`（11-30）就被删了，`--set _platform` 的变量名也已过时。`cnb check` 全绿 |
| 4 | **`spec.checks.dockerfiles` 是死代码** | `checks.CheckDockerfiles` 没有任何调用点、`plan.Plan.Dockerfiles` 没有任何消费者。把 `UV_VERSION` 改成 `9.9.9` 再跑 `cnb check` 仍然 `0 error(s)` |
| 5 | **层级倒挂：流水线调 just** | `run = ["just", "--set", "_platform", …]`。just 只应做转发，不该成为流水线的依赖；recipe 改名就静默断裂（缺陷 3） |
| 6 | **版本钉在配置里且已漂移** | `[spec.assets]` 钉 lifecycle `0.21.29` / uv `0.13.8` / procfile `5.15.9`，lock 是 `0.21.31` / `0.13.10` / `5.15.10`；`bundle/linux-amd64/binaries/uv/` 只有 `0.13.10`，Dockerfile 的 `COPY …/uv/${UV_VERSION}/uv` 展开成 `0.13.8` 必然失败 |
| 7 | **tag 靠手拼字符串** | `${registry}/offline-paketo/base:${derived.architecture}-debian`，改名/加前缀要全文搜 |

前 4 条互相放大：因为 checks 没接线（4），所以 argv 断裂（3）和版本漂移（6）
都不会被任何门禁发现。

## 二、目标与非目标

**目标**

1. 平台 × 变体 × libc 是**维度**，一次 plan 展开整个矩阵。
2. stage 之间有**依赖边**，不是线性列表；`--until` 降级为调试糖。
3. 每个 stage **类型化**，静态校验在 plan 阶段就报错（Dockerfile、context、
   COPY 源、脚本、物料 id、外部命令是否存在）。
4. **产出**声明化：镜像 tag、归档路径由协议生成，下游按名引用，不手拼。
5. 物料只按 **id** 引用，版本唯一来源是 lock；pipeline 里不允许钉版本。
6. checks 必须**接线**，`cnb check --scope pipeline` 覆盖全部静态可判定项。

**非目标**

- 不做并行执行、断点续跑、失败重试。
- 不做构建缓存（层缓存仍归 CNB lifecycle）。
- 不引入模板语言/条件表达式，仍是 TOML + 受控占位符。
- 应用打包（s-mart）仍归 bksmartpacker，不进 stage。

## 三、协议草案

### 3.1 顶层

```toml
apiVersion = "cnb/v2"
kind       = "Pipeline"

[metadata]
name = "offline-paketo-bk"
```

### 3.2 项目与矩阵

```toml
[project]
assets   = "../assets.toml"
registry = "localhost"

[project.matrix]
platforms = ["linux-amd64", "linux-arm64"]
variants  = ["debian", "distroless"]
libc      = ["gnu"]
```

展开规则：平台 × 变体 × libc 的笛卡尔积，每个组合是一个 **target**，
target id = `<arch>-<variant>-<libc>`（如 `arm64-distroless-gnu`）。

需要不对称的组合时用显式列表，矩阵是糖：

```toml
[[project.targets]]
platform = "linux-amd64"
variant  = "debian"
libc     = "gnu"
```

平台相关的基础镜像从 `[project]` 里拆出去，避免 `platform` 单值与 `base` 多键
共存的自相矛盾：

```toml
[platforms."linux-amd64"]
base = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim"
prep = "swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/debian:trixie-slim"

[platforms."linux-arm64"]
base = "…debian:trixie-slim-linuxarm64"
prep = "…debian:trixie-slim-linuxarm64"
```

### 3.3 stage：依赖图 + 类型化

```toml
[[stages]]
name  = "base"
needs = ["order"]
kind  = "image"

[stages.image]
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
context    = "."
build_args = { BASE_IMAGE = "${platform.base}" }
output     = "base"            # 产出名，tag 由协议生成
```

四类 stage（`kind`）：

| kind | 字段 | 静态校验 |
|---|---|---|
| `image` | `dockerfile`、`context`、`build_args`、`contexts`、`output` | Dockerfile 存在、context 存在、每个 `COPY`/`ADD` 源存在、build_arg 占位符可展开 |
| `script` | `script`、`args`、`env` | 脚本存在且可执行、args 占位符可展开 |
| `cnb` | `command`（`image` / `lifecycle` / `materials`）、`args` | 子命令存在、引用到的 output/asset 存在 |
| `shell` | `run`（argv）+ `requires`（要检查的文件） | 仅检查 `requires` 里的路径存在 |

`needs` 取代隐式顺序：`run --until` 只保留为调试用途，正常执行按拓扑排序，
`needs` 缺失或成环在 plan 阶段报错。

每个 stage 默认对**所有 target** 各跑一次；`per_target = false` 表示全局只跑一次
（如 `order` 生成、物料校验）。

### 3.4 产出与引用

```toml
[[stages]]
name  = "builder"
needs = ["base"]
kind  = "image"

[stages.image]
dockerfile = "docker/variants/${target.variant}/builder.dockerfile"
context    = "."
contexts   = { bundle = "${runtime.bundle}", buildpacks = "${runtime.project}/.build/buildpacks" }
build_args = { BASE_IMAGE_TAG = "${output.base}", LIFECYCLE_VERSION = "${asset.lifecycle.version}" }
output     = "builder"
```

- `${output.<name>}` 解析成该产出在当前 target 下的完整镜像引用
  `<registry>/<project>/<name>:<arch>-<variant>-<libc>`
- tag 规则集中实现（`internal/ref`），不在配置里拼
- 下游（runtime 加载、bksmartpacker）按产出名引用，不认 tag 字符串

### 3.5 物料

```toml
[project.assets]
lifecycle = {}                      # 版本取 lock
uv        = {}
```

- 只声明 id；**禁止**写 `version`（写了直接报错，版本唯一来源是 lock）
- `${asset.<id>.version}` 与 `${asset.<id>.path}` 两个占位符
- 声明了但 lock 里没有 → plan 报错

### 3.6 占位符命名空间

| 命名空间 | 例 | 来源 |
|---|---|---|
| `${target.*}` | `${target.platform}`、`${target.arch}`、`${target.variant}`、`${target.libc}`、`${target.container_platform}` | 当前 target |
| `${platform.*}` | `${platform.base}`、`${platform.prep}` | `[platforms.<p>]` |
| `${project.*}` | `${project.registry}`、`${project.name}` | `[project]` |
| `${runtime.*}` | `${runtime.repo}`、`${runtime.bundle}`、`${runtime.project}` | 解析出的根 |
| `${asset.<id>.*}` | `${asset.uv.version}` | lock |
| `${output.<name>}` | `${output.builder}` | 已声明产出 |

未知占位符在 plan 阶段报错（与 v1 一致）。

### 3.7 checks 由协议内建

不再需要手写 `[[spec.checks.dockerfiles]]`：`kind = "image"` 的 stage 自带
Dockerfile / context / COPY 源校验，`kind = "just"` 若保留也会校验 recipe 存在。

`cnb check --scope pipeline` 的职责变成：展开全部 target → 对每个 stage 跑
`kind` 对应的静态校验 → 报错带 `stage`/`target`/`file:line`。

## 四、改写示例

### 4.1 offline-paketo（生产 runtime）

```toml
apiVersion = "cnb/v2"
kind = "Pipeline"

[metadata]
name = "offline-paketo"

[project]
assets = "../assets.toml"
registry = "localhost"

[project.matrix]
platforms = ["linux-amd64", "linux-arm64"]
variants  = ["debian", "distroless"]
libc      = ["gnu"]

[platforms."linux-amd64"]
base = "…debian:trixie-slim"
prep = "…debian:trixie-slim"

[project.assets]
lifecycle = {}
uv = {}
fnm = {}
cnb = {}

[[stages]]
name = "order"
kind = "cnb"
per_target = false

[stages.cnb]
command = "generate"
args = ["buildpack-order", "--dir", "buildpacks/paketo", "--order", "${runtime.project}/docker/common/order.toml"]

[[stages]]
name = "base"
needs = ["order"]
kind = "image"

[stages.image]
dockerfile = "docker/variants/${target.variant}/base.dockerfile"
context = "."
build_args = { BASE_IMAGE = "${platform.base}", PREP_IMAGE = "${platform.prep}" }
output = "base"

[[stages]]
name = "builder"
needs = ["base"]
kind = "image"

[stages.image]
dockerfile = "docker/variants/${target.variant}/builder.dockerfile"
context = "."
contexts = { bundle = "${runtime.bundle}", buildpacks = "${runtime.project}/.build/buildpacks" }
build_args = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}", LIFECYCLE_VERSION = "${asset.lifecycle.version}" }
output = "builder"

[[stages]]
name = "runtime-pind"
needs = ["base"]
kind = "image"

[stages.image]
dockerfile = "docker/runtime/pind.dockerfile"
context = "docker/runtime"
contexts = { bundle = "${runtime.bundle}", runtime = "${runtime.project}/docker/runtime" }
build_args = { BASE_IMAGE_TAG = "${output.base}", BUNDLE_ARCH = "${target.platform}", PODMAN_STATIC_VERSION = "${asset.podman-static.version}" }
output = "runtime-pind"
```

要点：4 个 runtime stage（pind/dind × debian/distroless）收成 2 个；
变体由矩阵展开，不再写 `-debian` / `-distroless` 副本；不再调 `just`。

### 4.2 offline-paketo-bk（加载 runtime，不生产）

```toml
[[stages]]
name = "runtime-load"
needs = ["builder"]
kind = "script"
per_target = true

[stages.script]
script = "docker/runtime/load.sh"
args = ["pind", "${target.platform}", "${output.runtime-pind}"]
```

`offline-paketo-bk` 通过 `${asset.runtime-*.…}` 或产出传递拿到生产者镜像引用，
不再靠 `docker/runtime/load.sh` 自己拼 tag。

## 五、命令面变化

| 命令 | v1 | v2 |
|---|---|---|
| `pipeline plan` | 单 target | `--target <id>` 单看，`--all-targets` 展开矩阵，`--format json` 保留 |
| `pipeline run` | 线性 + `--from`/`--until` | 拓扑排序执行；`--target` 单选，`--stage` 指定起点，`--until` 保留为糖 |
| `pipeline variables` | 单 target | 需带 `--target`（或 `--all-targets`） |
| `check --scope pipeline` | 只校验结构 | 叠加 stage 类型校验（文件/COPY/asset/output 存在性） |
| `pipeline validate` | 语法 + 字段 | 语法 + 字段 + 依赖图无环 + 矩阵非空 |

## 六、迁移步骤（破坏性，一次切）

1. 新增 `internal/spec/pipeline`（v2 类型）+ `internal/ref`（tag/path 规则）
2. 重写 `internal/plan`：矩阵展开、`needs` 拓扑排序、四类 stage 展开与校验
3. 接线 `checks.CheckDockerfiles`（v1 已写好但没人调），并入 `cnb check --scope pipeline`
4. `pipeline run` 按 target 顺序执行，`--until` 保留
5. 两个项目的 `pipeline.toml` 改写（按 §四）
6. 删除 `internal/spec/profile` 与 v1 解析；同步 `CFG-007-pipeline.md`、
   `DES-012-pipeline.md`、`PRT-003-subproject-contract.md`、`GUD-012`

## 七、影响清单

| 面 | 影响 |
|---|---|
| 代码 | `spec/profile` → `spec/pipeline`；`plan`、`cli/pipeline_new.go`、`cli/cmd_check.go`、`checks` 接线；新增 `ref` |
| 配置 | 两个 `pipeline.toml` 全量重写；`assets.toml` 不变 |
| 脚本 | `project/*/justfile` 里的 `builder`/`runtime` 转发改成 `--target`；`docker/runtime/load.sh` 接口 |
| 门禁 | `just check` 的 `cnb check --all` 覆盖变重；`just ci-full` 的 arm64 段变成 `--all-targets --dry-run` |
| 文档 | CFG-007 重写、DES-012 重写、PRT-003 §二 recipe 表、GUD-012 命令表 |
| 兼容 | **不兼容 v1**；`apiVersion = "cnb/v1"` 直接报错并给出迁移提示 |

## 八、待拍板

1. **stage 是否保留 `kind = "shell"`（自由 argv）？**
   推荐保留但要求 `requires` 显式列文件，否则无法校验；不推荐 `just` 类 stage
   （层级倒挂，recipe 改名就断）。
2. **矩阵展开 vs 显式 `[[project.targets]]`？**
   推荐先实现显式列表（简单、无歧义），矩阵作为后续糖。
3. **`--until` 保留还是删除？**
   推荐保留（调试用），但 `run` 的正常语义按 `needs` 拓扑排序。
4. **runtime sidecar 归谁？**
   现在 offline-paketo 生产（4 段 stage）、bk 加载。v2 里建议：offline-paketo
   用 2 段 image stage 生产，bk 用 1 段 script stage 加载，中间靠产出名传递。
5. **切换方式？**
   推荐一次性破坏性切换（`cnb/v1` 直接报错），不做双版本共存。
