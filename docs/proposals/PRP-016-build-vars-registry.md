# 构建期变量登记表（两份合一，重写协议）

> 状态：**提案**。不修改代码，先定协议形态与迁移路径。
> 当前实现：[CFG-002-build-vars.md](../design/config/CFG-002-build-vars.md)（`project/build-vars.toml`）
> 与 [CFG-008-variables.md](../design/config/CFG-008-variables.md)（`buildpacks/paketo/variables.toml`）。

## 一、起因

现在有**两份**"构建期变量登记表"，各自说自己是"单一来源"：

| 文件 | 自称 | 条目 |
|---|---|---|
| `project/build-vars.toml` | 构建期环境变量注册表 | 17 |
| `buildpacks/paketo/variables.toml` | buildpack 输入变量登记表（单一来源） | 17 |

CFG-008 给的说法是"两者互补"：`variables.toml` 是 buildpack 视角，`build-vars.toml`
是全构建期契约。这个说法要经得起两个问题的检验：

1. 它们登记的是**两种东西**，还是**同一种东西的两组字段**？
2. 这份"互补"的知识，**有没有被任何检查消费**？

## 二、审计

### 2.1 条目重叠 9/17

| 集合 | 变量 |
|---|---|
| 两边都登记（9） | `BP_CPYTHON_RM_SETUPTOOLS`、`BP_CPYTHON_VERSION`、`BP_GO_MIRROR`、`BP_GO_VERSION`、`BP_NODE_VERSION`、`BP_PIP_FIND_LINKS`、`UV_INDEX_URL`、`UV_NO_INDEX`、`UV_PYTHON_INSTALL_MIRROR` |
| 只在 build-vars（8） | `CNB_APP_DIR`、`CNB_LAYERS_DIR`、`CNB_OCI_TOOL`、`CNB_PLATFORM_API`、`HTTP_PROXY`、`HTTPS_PROXY`、`PIP_INDEX_URL`、`UV_HTTP_TIMEOUT` |
| 只在 variables（8） | `BP_LOG_LEVEL`、`BP_NODE_OPTIMIZE_MEMORY`、`BP_PIP_REQUIREMENT`、`FNM_NODE_DIST_MIRROR`、`GOPROXY`、`NPM_CONFIG_REGISTRY`、`UV_EXTRA_INDEX_URL`、`UV_PYTHON_DOWNLOADS_JSON_URL` |

重叠的 9 个，`name` / `aliases` / `description` 三个字段**两处各写一份**：

```
BP_GO_VERSION
  build-vars.toml : "Go runtime version"
  variables.toml  : "Go SDK 版本；未设置时读 go.mod 的 go 指令，最后回退 buildpack 默认"
```

### 2.2 字段不重叠——这才是"互补"的来源

| `build-vars.toml` 独有 | `variables.toml` 独有 |
|---|---|
| `type`、`kind`、`allowed_sources`、`readers`、`phase`、`required`、`sensitive`、`default_policy`、`validation`、`deprecated`、`replacement` | `owner`、`buildpack`、`default`、`defined_in` |

- `build-vars.toml` 回答：**这个变量的契约**（什么类型、谁能注入、谁读、哪个阶段、是否必需、能否敏感、取值怎么校验）
- `variables.toml` 回答：**归属与落点**（哪个 buildpack、哪个脚本、默认值）

同一个实体的两组字段，被拆成两个文件。后果：

- 新增一个变量要改**两处**，漏一处不会报错
- `description` / `aliases` 两处维护，措辞已经开始不一致
- 默认值有两套表达（`default` vs `default_policy`），读代码要同时看两份

### 2.3 两份校验都是空转

| 登记表 | 校验代码 | 挂在哪个 scope | 被谁调用 |
|---|---|---|---|
| `build-vars.toml` | `internal/buildconfig.Check` / `CheckValues` | `ScopeConfig` | **无** |
| `variables.toml` | `internal/check/buildvars.Check` | `ScopeConfig`（同一个） | **无** |

`just check` 只跑 `--scope materials`；项目 justfile 只跑 `--scope pipeline`；
CI 跑的是 `just check`。`cmd_check` 只在**不传 `--scope`** 时才跑全部——没人这么调。

### 2.4 `variables.toml` 的注释在说谎

文件头写着：

> CI 会校验 `buildpacks/paketo/*/bin/*` 中引用的 `BP_*` 必须在此登记。

这条检查**不存在**：`buildvars.Check` 只查 name 格式、重复、`buildpack` / `defined_in`
必填、`defined_in` 指向的文件存在。没有任何代码扫 `bin/*` 的变量引用。

## 三、结论：不是"两种东西"，是一种东西被拆了

- 两份登记的对象**相同**：构建期变量
- 切分维度（契约 / 归属）不是两个实体，是同一实体的两组字段
- 于是每份都只有一半信息，且都要单独维护、单独校验（还都没接线）

**决定：合并成一份 `project/build-vars.toml`，schema 升到 2，字段取并集。**

## 四、新协议

```toml
schema_version = 2

[[var]]
name        = "BP_GO_VERSION"          # 唯一键
type        = "string"                 # string | url | int | bool | duration | enum
kind        = "runtime-version"        # contract | runtime-version | infra | tool
owner       = "paketo"                 # paketo | tool | ours
buildpack   = "paketo-buildpacks/go-dist"   # 归属；all = 所有 buildpack 通用
readers     = ["buildpack"]            # cnb | lifecycle | buildpack
defined_in  = ["go-dist/bin/build"]    # readers 含 buildpack 时必填，可多条
phase       = "build"                  # host | build
default     = ""                       # 具体默认值；空 = 无默认
default_policy = "buildpack"           # none | buildpack | tool
allowed_sources = ["buildpack"]        # cli | run | build | lifecycle
required    = false
sensitive   = false
aliases     = ["BP_GO_SDK_VERSION"]
validation  = { pattern = "" }         # enum / min / max / pattern
deprecated  = false
replacement = ""
description = "Go SDK 版本；未设置时读 go.mod 的 go 指令，最后回退 buildpack 默认"
```

### 字段归属（相对两份旧格式）

| 字段 | 来自 | 变化 |
|---|---|---|
| `name` / `type` / `kind` / `phase` / `required` / `sensitive` / `default_policy` / `allowed_sources` / `validation` / `deprecated` / `replacement` | build-vars | 不变 |
| `readers` | build-vars | 保留：粗粒度角色（`cnb` / `lifecycle` / `buildpack`） |
| `owner` / `buildpack` / `default` / `defined_in` | variables | 并入 |
| `aliases` / `description` | 两边都有 | **只留一份** |

**`readers` 与 `defined_in` 不重复**：前者是"什么角色读"（`CNB_APP_DIR` 由 lifecycle
读，没有脚本落点），后者是"具体哪个脚本读"。规则：`readers` 含 `buildpack` 时
`defined_in` 必填；否则必须为空（写了就是错）。

## 五、校验规则（`check --scope config` 真正要做的）

1. 现有字段合法性：`type` / `kind` / `phase` / `default_policy` / `allowed_sources` 取值、
   `name` 格式、重复检测、`required` 时不得有 `default`、`sensitive` 时不得有 `default`
2. `buildpack` 必须能在 `buildpacks/paketo/` 下找到、`defined_in` 文件必须存在
3. **脚本引用必须登记**（`variables.toml` 注释里承诺、目前不存在的检查）：
   扫 `buildpacks/paketo/*/bin/*` 与 `buildpacks/paketo/common/*.sh`，凡出现的
   `[A-Z][A-Z0-9_]*` 变量引用都必须在本表登记（配一份显式白名单：shell/工具的内置变量）
4. `aliases` 不允许与其他变量的 `name` 冲突；`deprecated` 必须带 `replacement`
5. `owner = paketo` 时 `aliases` 必须是官方别名（与登记表内 `aliases` 一致，不额外推）

## 六、门禁接线

`just check` 增加：

```just
check: _ensure_tools
    @{{_cnb_bin}} check --scope config --scope materials --assets … .
```

否则新校验仍然空转——这一条是本提案的一半价值。

## 七、迁移

| 步骤 | 内容 |
|---|---|
| 1 | 数据合并：17+17 → 一份（重叠 9 条取并集，`description` 取信息更全的那条） |
| 2 | `spec/buildconfig` 升级到 schema 2（新字段 + 未知 schema 拒绝并提示） |
| 3 | 删 `spec/buildvars`（`variables.toml` 不再存在） |
| 4 | `internal/check/buildvars` 的检查并入 `internal/buildconfig`（含 `defined_in` 存在性） |
| 5 | 删除 `buildpacks/paketo/variables.toml` |
| 6 | `cnb config list` 输出加 `owner` / `buildpack` 列 |
| 7 | 实现 §五-3 的脚本引用扫描（含白名单） |
| 8 | `just check` 接 `--scope config` |
| 9 | 文档：CFG-002 重写为 schema 2；CFG-008 删除并指向 CFG-002 |

## 八、被否的选项

| 选项 | 否的原因 |
|---|---|
| 保留两份，靠"互补"解释 | 同一变量登记两次；`description` 两处维护；新增变量改两处且不会报错 |
| 只留 `build-vars.toml` | 丢 `owner` / `buildpack` / `default` / `defined_in`——"变量落在哪个脚本"是排查问题的第一条线索 |
| 只留 `variables.toml` | 丢 `type` / `allowed_sources` / `required` / `validation`——契约层没了 |
| 两份都接进门禁，不合并 | 校验能跑起来，但重复登记与两套默认值表达留着 |
| 把登记表做成运行时强制（cnb 在 build 时按表校验注入） | 成本高、涉及 executor；先做静态校验，运行时强制另立提案 |
| 登记表改成生成物（从脚本注释生成） | 生成物的准确性依赖脚本，且"契约"字段（谁能注入）无法从脚本推出 |

## 九、待定

| # | 问题 | 倾向 |
|---|---|---|
| 1 | 文件名沿用 `build-vars.toml`？ | 是（已有 CFG-002、justfile、executor 都在用这个名字） |
| 2 | 旧 `schema_version = 1` 是否兼容读取？ | 否：直接拒绝并提示"按新协议重写"（当前只有一份文件，没有外部消费方） |
| 3 | 脚本引用扫描的变量白名单粒度 | 精确名单（`PWD` / `HOME` / `IFS` 等 + buildpack 内部循环变量），误报就补名单 |
| 4 | `owner = paketo` 的 `aliases` 是否需要与官方 buildpack 源码比对 | 否：官方别名仍在登记表里人手维护，不引外部依赖 |
