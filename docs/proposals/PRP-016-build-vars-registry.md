# 构建期变量登记表（两份合一，同时裁掉零消费字段）

> 状态：**提案**。不修改代码，先定协议形态与迁移路径。
> 当前实现：[CFG-002-build-vars.md](../design/config/CFG-002-build-vars.md)（`project/build-vars.toml`）
> 与 [CFG-008-variables.md](../design/config/CFG-008-variables.md)（`buildpacks/paketo/variables.toml`）。

## 一、起因

现在有**两份**"构建期变量登记表"，各自说自己是"单一来源"：

| 文件 | 自称 | 条目 | 字段数 |
|---|---|---|---|
| `project/build-vars.toml` | 构建期环境变量注册表 | 17 | 14 |
| `buildpacks/paketo/variables.toml` | buildpack 输入变量登记表（单一来源） | 17 | 7 |

两个问题决定怎么处理：

1. 它们登记的是**两种东西**，还是**同一种东西的两组字段**？
2. 这些字段**有没有被任何检查或代码消费**？

## 二、审计

### 2.1 条目重叠 9/17

| 集合 | 变量 |
|---|---|
| 两边都登记（9） | `BP_CPYTHON_RM_SETUPTOOLS`、`BP_CPYTHON_VERSION`、`BP_GO_MIRROR`、`BP_GO_VERSION`、`BP_NODE_VERSION`、`BP_PIP_FIND_LINKS`、`UV_INDEX_URL`、`UV_NO_INDEX`、`UV_PYTHON_INSTALL_MIRROR` |
| 只在 build-vars（8） | `CNB_APP_DIR`、`CNB_LAYERS_DIR`、`CNB_OCI_TOOL`、`CNB_PLATFORM_API`、`HTTP_PROXY`、`HTTPS_PROXY`、`PIP_INDEX_URL`、`UV_HTTP_TIMEOUT` |
| 只在 variables（8） | `BP_LOG_LEVEL`、`BP_NODE_OPTIMIZE_MEMORY`、`BP_PIP_REQUIREMENT`、`FNM_NODE_DIST_MIRROR`、`GOPROXY`、`NPM_CONFIG_REGISTRY`、`UV_EXTRA_INDEX_URL`、`UV_PYTHON_DOWNLOADS_JSON_URL` |

重叠的 9 个，`name` / `aliases` / `description` 两处各写一份，`description` 已开始不一致：

```
BP_GO_VERSION
  build-vars.toml : "Go runtime version"
  variables.toml  : "Go SDK 版本；未设置时读 go.mod 的 go 指令，最后回退 buildpack 默认"
```

### 2.2 字段使用率（合并前必须先看这个）

`build-vars.toml`（17 条）：

| 字段 | 出现 | 取值 | 判断 |
|---|---|---|---|
| `name` / `type` / `kind` / `allowed_sources` / `readers` / `phase` / `required` / `sensitive` / `default_policy` / `description` | 17/17 | — | 每条都写，但见下 |
| `phase` | 17/17 | `build` × 16、`host` × 1（`CNB_OCI_TOOL`） | 一个例外的字段 |
| `required` | 17/17 | `true` × 1（`CNB_PLATFORM_API`） | 一个例外的字段 |
| `sensitive` | 17/17 | `true` × 2（`HTTP_PROXY` / `HTTPS_PROXY`） | 两个例外的字段 |
| `validation` | **2/17** | 1 个 `pattern`、1 个 `enum` | 只有 2 条用 |
| `aliases` | **1/17** | — | 只有 1 条用 |
| `deprecated` / `replacement` | **1/17** | — | 只有 1 条用 |

`variables.toml`（17 条）：`name` / `owner` / `buildpack` / `default` / `defined_in` / `description`
全 17 条都有（`default` 有 9 条是空）；`aliases` 只有 2 条。

### 2.3 这些字段没有执行者

| 字段 | 唯一"消费者" | 实际生效 |
|---|---|---|
| `allowed_sources` | `check --scope config` 里检查非空 | ✗ 没人跑；**executor 根本不读这张表** |
| `type` / `validation` | `checkEnvFiles` 校验 `build.env` / `override.env` 的取值 | ✗ 同一个 scope，没人跑 |
| `sensitive` | 无 | ✗ 日志脱敏未实现 |
| `readers` / `phase` / `required` / `default_policy` / `kind` | 无（`kind` 只出现在 `cnb config list` 的展示列） | ✗ |
| `buildpack` | 无 | 且**可从 `defined_in` 前缀推导**（`go-dist/bin/build` → `go-dist`） |

`bksmartpacker` 里没有任何代码读 `build-vars.toml`；`cnb` 里只有 `cnb config list`（展示）
与 `check --scope config`（无人调用）。

### 2.4 三处文档与代码不符

| 文档 | 声称 | 实际 |
|---|---|---|
| CFG-002 | "executor 按 `allowed_sources` 汇总注入" | executor 不读该表 |
| CFG-002 | "`check --scope config` 用它检查 `build.env`/`override.env`" | 代码有，但 scope 没接线（无人调用） |
| `variables.toml` 头部 | "CI 会校验 `buildpacks/paketo/*/bin/*` 中引用的 `BP_*` 必须登记" | 该检查不存在 |

## 三、结论

1. **是同一种东西被拆成两组字段** → 合并
2. **但不做字段并集**：19 个字段里有 11 个零执行者或可推导 → 合并的同时裁掉

一个"登记表"只要回答三件事就够：**它是什么、谁读它、默认值是什么**。其余
（类型、谁能注入、是否敏感、取值规则）都属于"运行时要强制的契约"——而运行时
现在没有任何一处强制它们，先加回字段只是让表变胖。

## 四、新协议

```toml
schema_version = 2

[[var]]
name        = "BP_GO_VERSION"        # 必需，唯一键
description = "Go SDK 版本；未设置时读 go.mod 的 go 指令，最后回退 buildpack 默认"  # 必需
owner       = "paketo-official"      # 必需，见下表
readers     = ["go-dist"]            # 必需：谁读它（buildpack 目录名，或 cnb / lifecycle）
default     = ""                     # 可选：代码里的默认值；无默认则省略
aliases     = ["BP_GO_SDK_VERSION"]  # 可选：等价的其它名字
```

字段数 **6（必需 4 + 可选 2）**，对比合并前的 14 + 7。

### `owner`：区分"官方规范"与"我们的实现"

原来的 `paketo` / `tool` / `ours` 三值有歧义——`BP_GO_MIRROR` 标 `ours`，但名字却是
Paketo 风格；`BP_CPYTHON_VERSION` 标 `paketo`，名字确实是官方的，实现却是我们的。

| 值 | 含义 | 判据 | 现有条目 |
|---|---|---|---|
| `paketo-official` | 官方 Paketo buildpack 定义的变量（名字与语义都对得上官方文档） | 官方 buildpack 认这个变量 | `BP_CPYTHON_VERSION`、`BP_CPYTHON_RM_SETUPTOOLS`、`BP_PIP_REQUIREMENT`、`BP_PIP_FIND_LINKS`、`BP_GO_VERSION`、`BP_NODE_VERSION`、`BP_NODE_OPTIMIZE_MEMORY`、`BP_LOG_LEVEL` |
| `paketo-offline` | 我们离线 buildpack 自建的变量（常借用 `BP_` 前缀） | 官方没有，我们造的 | `BP_GO_MIRROR` |
| `cnb-offline` | 我们 cnb 工具自建的变量 | 只由 cnb 自己消费 | `CNB_OCI_TOOL` |
| `cnb-spec` | CNB 规范定义的平台契约（名字与语义来自规范） | 规范里写着的 | `CNB_APP_DIR`、`CNB_LAYERS_DIR`、`CNB_PLATFORM_API` |
| `tool` | 第三方工具原生变量 | uv / pip / npm / fnm / go 认它 | `UV_INDEX_URL`、`UV_EXTRA_INDEX_URL`、`UV_NO_INDEX`、`UV_PYTHON_INSTALL_MIRROR`、`UV_PYTHON_DOWNLOADS_JSON_URL`、`UV_HTTP_TIMEOUT`、`PIP_INDEX_URL`、`GOPROXY`、`NPM_CONFIG_REGISTRY`、`FNM_NODE_DIST_MIRROR` |
| `standard` | 生态通例，不属于某个工具 | HTTP 代理这类通用约定 | `HTTP_PROXY`、`HTTPS_PROXY` |

判据是**这个名字有没有被官方定义过**——也就是"坑有没有被占"。只要官方定义了这个
变量名，就记 `paketo-official`；哪怕我们在这个变量上又加了官方没有的行为，名字仍然
是官方的（使用方会按官方语义理解它）。

反过来，`paketo-offline` 只用于**官方根本没有这个变量名**的情况——即使我们借用了
`BP_` 前缀。典型例子：`BP_GO_MIRROR` 官方没有，官方用的是
[`BP_DEPENDENCY_MIRROR`（及 `BP_DEPENDENCY_MIRROR_<HOSTNAME>`）](https://paketo.io/docs/howto/configuration/)，
两者名字不同、互不覆盖。

### `readers`：替换 `defined_in`（原来那条路径说不通）

`defined_in` 有两个问题：

1. **不一定是单个脚本**：`common/uv.sh` / `common/python-sources.sh` 是被多个 buildpack
   source 的共享库，`defined_in = "common/uv.sh"` 既不是"某个 buildpack 的脚本"，
   也和 `buildpack = "paketo-buildpacks/cpython"` 自相矛盾（现有 5 条这样）
2. **路径没有锚点**：`go-dist/bin/build` 是相对 `buildpacks/paketo/` 的——这个锚点
   只存在于人的记忆里；配置里任何路径都该显式锚定

改成"谁读它"：

```toml
readers = ["go-dist"]                 # buildpack 目录名
readers = ["cnb", "lifecycle"]        # 平台侧
readers = ["all"]                     # 所有 buildpack 通用（BP_LOG_LEVEL）
```

- 值域：`buildpacks/paketo/` 下的目录名 ∪ `cnb` ∪ `lifecycle` ∪ `all`
- 不写脚本路径：脚本会重命名/移动，模块名稳定
- "具体哪个脚本读"由代码本身回答（`grep` 一条命令的事），不放进登记表

### 删掉的字段

| 字段 | 处理 |
|---|---|
| `deprecated` / `replacement` | **删**。弃用的变量直接从表里删掉，不保留标记；而且现有唯一一条 `CNB_OCI_TOOL` 的 `replacement = "--oci-tool"` 指向一个**不存在**的命令行参数（`cnb` 没有该 flag），变量本身也仍被 `container/oci.go` 读取——所谓"弃用"并不成立 |
| `buildpack` | **删**：`readers` 已经说明归属 |
| `readers`（旧义：cnb/lifecycle/buildpack 角色） | **并入新 `readers`**（值换成模块名，平台侧保留 `cnb` / `lifecycle`） |
| `kind` | **删**：纯展示标签 |
| `type` / `validation` | **删**：只服务取值校验，而校验未接线 |
| `allowed_sources` | **删**：零执行者（executor 不读该表） |
| `phase` / `required` | **删**：各只有 1 条例外，且零执行者 |
| `sensitive` | **删**：零执行者（脱敏未实现） |
| `default_policy` | **删**：与 `default` 重复 |

## 五、校验规则（`check --scope config`）

裁剪后仍然能做的静态检查：

1. `name` 格式（`^[A-Z][A-Z0-9_]*$`）、不重复、`aliases` 不与其它 `name` 冲突
2. `readers` 里的每一项必须是 `buildpacks/paketo/` 下的目录名，或 `cnb` / `lifecycle` / `all`
3. **脚本引用必须登记**（`variables.toml` 注释里承诺、目前不存在的检查）：
   扫 `buildpacks/paketo/*/bin/*` 与 `common/*.sh`，凡出现的 `[A-Z][A-Z0-9_]*` 变量引用
   都必须在本表登记（配一份显式白名单：shell 内置变量与脚本内部变量）

删掉的字段对应的校验（取值、来源、脱敏）**随字段一起去掉**——它们本来就没人跑。

## 六、门禁接线

`just check` 增加 `--scope config`：

```just
check: _ensure_tools
    @{{_cnb_bin}} check --scope config --scope materials --assets … .
```

否则新校验仍然空转。

## 七、迁移

| 步骤 | 内容 |
|---|---|
| 1 | 数据合并 + 裁剪：17+17 → 一份（按 §四 的新字段） |
| 2 | `spec/buildconfig` 升 schema 2；旧 `schema_version = 1` 直接拒绝并提示"按新协议重写" |
| 3 | 删 `spec/buildvars`、`internal/check/buildvars`（其余检查并入 `internal/buildconfig`） |
| 4 | 删 `buildpacks/paketo/variables.toml` |
| 5 | `cnb config list` 输出改成新字段（name / owner / defined_in / description） |
| 6 | 实现 §五-4 的脚本引用扫描（含白名单） |
| 7 | `just check` 接 `--scope config` |
| 8 | 文档：CFG-002 按新协议重写；CFG-008 删除并指向 CFG-002；三处"文档与代码不符"一并修正 |

## 八、被否的选项

| 选项 | 否的原因 |
|---|---|
| 字段并集（19 个字段） | 11 个字段零执行者或可推导；表越胖，真信息越难看到 |
| 保留两份，靠"互补"解释 | 同一变量登记两次；`description` 两处维护；新增变量改两处且不会报错 |
| 只留 `build-vars.toml` | 丢 `owner` / `defined_in` / `default`——"变量落在哪个脚本"是排查问题的第一条线索 |
| 只留 `variables.toml` | 丢 `deprecated` / `replacement`；也丢 `description` 里更全的那一份 |
| 保留 `deprecated` / `replacement` 标记 | 弃用就从表里删；而且现有那条 `replacement` 指向不存在的参数，字段本身也没校验过 |
| 保留 `defined_in`（脚本路径） | 共享库被多个 buildpack source，"某个脚本"不成立；路径又没有锚点。改用 `readers`（模块名） |
| 合并但保留 `type`/`validation` 备用 | 备用的前提是"将来会接线"；真要接线时再加，字段加回来是一行的事 |
| 把登记表做成运行时强制（按 `allowed_sources` 校验注入） | 需要 executor 改造 + 脱敏实现，属另一个提案；先做静态登记 |

## 九、待定

| # | 问题 | 倾向 |
|---|---|---|
| 1 | 文件名沿用 `build-vars.toml`？ | 是（CFG-002、justfile、`cnb config` 都在用这个名字） |
| 2 | `readers` 里 buildpack 目录名与 `cnb` / `lifecycle` 混在一个数组里，要不要分成两类 | 不拆：一个变量本来就可能两边都读（如 `CNB_PLATFORM_API`），数组能同时表达 |
| 3 | 脚本引用扫描的变量白名单粒度 | 精确名单（`PWD` / `HOME` / `IFS` 等 + 脚本内部循环变量），误报就补名单 |
| 4 | 将来要做运行时强制（取值校验 / 脱敏）时字段怎么加 | 那时按需加 `type` / `validation` / `sensitive`，并同时落执行者 |
| 5 | `CNB_OCI_TOOL` 是否真的弃用 | 不弃用：代码仍在读它；要么保留为正常条目，要么先做 `--oci-tool` 参数再删环境变量 |
| 6 | `BP_GO_MIRROR` 是否改用官方的 `BP_DEPENDENCY_MIRROR` | **保持 `BP_GO_MIRROR`**，理由见 §九-6 的展开：那是 sh 实现带来的差异，不是配置写错 |

### 九-6 展开：为什么不用官方的 `BP_DEPENDENCY_MIRROR`

官方语义（libpak `dependency_cache.go`）：

- `BP_DEPENDENCY_MIRROR`（所有 host）/ `BP_DEPENDENCY_MIRROR_<HOSTNAME>`（host 专属；
  host 编码为大写、`.`→`_`、`-`→`__`）
- 取值 `https://` 或 `file://`，可用 `mirror=<uri>,skip-path=<前缀>` 参数，mirror 里可写 `{originalHost}`
- **保留原始 path**：`https://go.dev/dl/x.tar.gz` + `https://m.example/golang/`
  → `https://m.example/golang/dl/x.tar.gz`

三处对不上：

| 问题 | 说明 |
|---|---|
| 范围 | 官方作用于**所有 buildpack 的所有依赖**；我们只有 Go 一处用它 → 用户设了它，Go 生效、node/python 静默忽略，比没有该变量更难查 |
| 路径布局 | 官方保留原始 path，我们的镜像源（阿里云）是扁平布局 → 必须写 `skip-path=/dl/` 才对得上，而"要不要写"取决于镜像源目录结构 |
| 多源回退 | 我们是四级链（env → builder 内嵌 `/cnb/share/go/mirror` → 阿里云 → go.dev），官方一个变量一个值 |

根因是**实现语言**：上面这些语义由 libpak（Go 库）替官方 buildpack 实现，我们的 buildpack
是 POSIX sh，要用官方变量就得在 shell 里重写 hostname 解码、逗号参数解析、`skip-path`
路径重写。所以保持 `BP_GO_MIRROR`，登记为 `paketo-offline`，并在 `description` 里写明
官方对应变量是 `BP_DEPENDENCY_MIRROR`。
