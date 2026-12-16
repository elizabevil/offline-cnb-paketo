# AI 代理入口

> 面向在此仓库工作的 AI 代理。**先读本页，再动手。**
> 本页是唯一入口；仓库根目录不再放置指针文件。

## 一、开工前必读

| 文档 | 用途 |
|---|---|
| [AI-002-doc-standard.md](AI-002-doc-standard.md) | **文档标准（根本约束）**：目录身份、一文档一主题、状态约定 |
| [AI-003-git-workflow.md](AI-003-git-workflow.md) | 提交规范：一提交一事、禁止修补堆积、改历史后验证树未变 |
| [AI-004-go-build.md](AI-004-go-build.md) | Go 规范与实战反模式、提交前自查 |
| [AI-008-test-standard.md](AI-008-test-standard.md) | **测试规范**：给用户命令的规则、测试目录边界、验收分层 |
| [AI-005-mistakes.md](AI-005-mistakes.md) | **协作事故记录**：真实犯过的错与判据，提交前自查 |
| [../project/README.md](../project/README.md) | **项目级约束**：环境、操作流程、已知缺陷（可随时修改） |
| [AI-006-package-layout.md](AI-006-package-layout.md) | 包与目录分层 |
| [GUD-009-pitfalls.md](../guides/troubleshooting/GUD-009-pitfalls.md) | 19 条真实故障：现象 → 原因 → 修法 |
| [PRT-003-subproject-contract.md](../design/base/protocol/PRT-003-subproject-contract.md) | 子项目 justfile 契约 |
| [PRT-002-protocol-spec.md](../design/base/protocol/PRT-002-protocol-spec.md) | spec/* 的 API 形状与测试要求 |
| [DES-001-architecture.md](../design/base/DES-001-architecture.md) | 当前架构与两条案例流程 |
| [DES-012-pipeline.md](../design/base/DES-012-pipeline.md) | 路径链条与执行语义 |
| [DES-013-protocol-layers.md](../design/base/DES-013-protocol-layers.md) | 协议分层与命名约束 |

## 二、常用命令

> 调用形态：可调项写成 `key=value` 且**必须放在 recipe 名之前**，
> 环境变量等价（`just variant=distroless builder` /
> `BKS_BUILDER_VARIANT=distroless just builder`）。速查见
> [GUD-012-just-invocation.md](../guides/GUD-012-just-invocation.md)。

```bash
just                 # 列出全部配方（每个 recipe 的最后一行注释就是用法）
just tools           # 构建 cnb（bksmartpacker 源码存在时一并构建）
just check           # check 层：结构 + 单测 + 文档 + 参数约定 + 配置自检
just ci              # 本地门禁：lint + check（不含物料，无 bundle 也能跑）
just ci-full         # 全量回归：ci + 物料校验 + arm64 交叉编译/物料/计划

# 本地缓存（宿主 .cache，按作用域/生命周期分层）
just --justfile project/offline-paketo-bk/justfile cache-size
just --justfile project/offline-paketo-bk/justfile cache-prune        # 默认只清单次产物
```

单包（`script/tools/cnb`）：

```bash
gofmt -l .
go vet ./...
go test ./...
golangci-lint run --config ../.golangci.yml ./...
```

> 涉及容器（podman/docker）的步骤无法在受限沙箱执行，需在宿主机验证；
> 失败时把完整日志贴出来，不要只描述现象。

## 三、不可违反的约束

1. **配置即接口**：字段命名遵循 [DES-013-protocol-layers.md](../design/base/DES-013-protocol-layers.md) 第七章：
   - 表名是名词，键是该名词的属性
   - 禁用 `root` / `info` / `data` / `value` / `file` 这类泛词
   - 列表用复数，单值用单数
   - 布尔表达「开启什么」，不用双重否定
   - 时间/大小单位写在值里或后缀里
   - 字段名 = Go 字段 = 占位符路径，改一处必须同步三处
2. **路径锚点只有一个**：配置里的路径一律相对 `pipeline.toml` 目录（协议展开成绝对
   路径写进 argv）；物料在 bundle 里的位置由 `${asset.<id>.path}` 给出（取值，
   不是配置里写的路径）。协议**不提供"根"占位符**——常量、派生值、靠猜的路径
   都不占协议位置。
3. **只做展开与执行**：stage 的 `run` 是 argv，原样交给 execve，不解析命令行语义。
4. **单一事实来源**：物料版本只写在 `project/assets.toml`；
   `project/assets.lock.toml` 是**本地产物**（哈希锁），不入库——cnb 内嵌 VCS
   信息后每次构建哈希都变，入库只会产生无意义的变更记录。
5. **提交历史**：不新增"修补上一个提交"的提交，直接 fixup；改历史后
   `git diff <整理前 sha> HEAD` 必须为空。
6. **文档分层**：`design/` 当前、`proposals/` 未来、`archive/` 历史；
   过时内容移入 archive，不留在当前文档里。
7. **文档标准**：遵守 [AI-002-doc-standard.md](AI-002-doc-standard.md)；改文档前先列影响清单并等确认。
8. **改动前先确认方案**：任何涉及结构/命令/文档分类的改动，先给出方案与影响清单，等确认后再动手；不边想边改。
   **方向的确认不等于设计的确认**：用户给的是"做这件事"（方向），不是"按我想的落点做"（设计）。
   同一需求存在多个合理落点时必须先列候选再动手，典型歧义：
   - 方法挂在**哪个对象**上（配置对象 `Options` / 领域对象 `Material`）
   - 包放**顶层还是嵌套**（多消费者 / 单消费者）
   - 逻辑放 `spec`（协议）还是业务包（I/O、状态）
   只有**唯一合理落点**时才可以直接实施；否则先问一句，不要从最顺手的那个开始写。
9. **方案落盘**：方案/设计先写成文档（`proposals/` 或 `design/`）再实施，不留只在对话里的决定。
10. **协议不写死文件系统路径**：协议里的路径只能来自三处——配置显式声明、
    运行时推导（如当前可执行文件）、或已有配置（如清单的 `[bundle].path`）。
    **不要在协议常量里写死相对路径**（如 `script/bin/cnb-<arch>`）：那会引入
    第二个路径锚点（协议自己的规则是"路径锚在 pipeline.toml 目录"），而且
    使用方看不见它——实际行为必须在配置或工具输出里看得见。
11. **新增字段前先找消费点**：协议/配置的每个字段都要能回答"**谁写它、谁读它**"。
    写不出消费点就不加——**零消费点的字段是配置噪音**（PRT-004 §3.4.0）。
    判断动作：`grep` 字段名，确认至少一处非测试代码在读它；读不到就删。
    反例：cnb 二进制的路径曾是配置项 `host_tool` → `runner` → `[tools].cnb`，
    反复改名三轮，而仓库里**从未有任何配置写过它**（见 AI-005 A8）；默认值
    `script/bin/cnb-<arch>` 又是协议写死的路径（见 AI-005 A9）。
    正确做法：可执行文件由 **stage kind 决定**（对应 k8s 的"镜像提供 entrypoint"），
    路径是协议规则；真要覆盖时再加（对应 k8s 覆盖 entrypoint 的位置）。

## 四、改动后自查

```bash
just ci          # 提交前：lint + check
just ci-full     # 发布前：再追加物料校验与 arm64 工具/物料/计划
```

| 改了什么 | 还要做什么 |
|---|---|
| 配置字段 | 同步结构体、校验文案、示例配置、占位符表、文档、测试夹具 |
| Go 代码 | `just tools`；`project/assets.lock.toml` 是本地产物，不需要提交 |
| 新增协议/配置字段 | 先 grep 出消费点；没有消费点就删（AI-001 §三 第 11 条） |
| 协议里出现路径 | 路径来自配置 / 运行时 / 已有配置，不写死（AI-001 §三 第 10 条） |
| 文档 | 无死链；过时内容不留在 `design/`；`docs/README.md` 索引同步 |
| CI | 本地跑 `just ci` / `just ci-full`；workflow 只跑 check 层，不下载物料 |

## 五、协作方式

> 来自实际协作中反复出现的问题；违反其中一条，通常就是一次返工。

1. **先读文档，再动手**：涉及缓存、物料、交付产物、分层的改动，先读对应的
   `design/` 文档，并在方案里引用其中的约束；不能凭记忆推断。文档没写清楚时再问。
2. **先复述需求，再给方案**：把目标、边界、验收用几句话复述，确认无误再出方案。
   不要用方案代替确认。
3. **质询不等于授权**："为什么不……""你怎么不……"是在指出问题，不是"现在去改"。
   没有明确指令时只回答，不动代码。
4. **一次只改一件事**：用户没要求的结构调整不做。需要动结构时，先列影响清单
   （代码、文档、测试、缓存），等确认后再执行。
5. **只给一版方案**：不并行推多个候选；方案被否后先问原因，不要立刻换方向重来。
6. **说完整的话**：不用电报体、不拿表格代替说明；术语写全，结论要有依据。
7. **交付可复核的证据**：改动后贴出命令与输出（测试结果、缓存目录、日志行），
   不要只说"已验证"。
8. **先查事故记录**：动测试、加用例、给命令、改生成物之前，先看
   [AI-005-mistakes.md](AI-005-mistakes.md) 的自查表（五条判据）。
9. **给命令要给到能直接跑**：见 [AI-008-test-standard.md](AI-008-test-standard.md) §1——
   不写"待验证"了事；简单验证给完整命令，复杂验证落盘成脚本再给一行
   `bash <绝对路径>`；路径用绝对路径或写明执行目录，不用相对路径让用户猜。
10. **报错先诊断，后动手**：用户贴日志或报失败时，先给
   「错误原文 → 根因（含复现证据）→ 影响面 → 修复方案」，然后**停下来等批准**；
   诊断未确认前不改代码。能本地复现的一定复现（例如用 `just --evaluate`
   展示变量求值、用 `sh -c` 展示展开结果），不要用"可能是……"代替定位。
11. **just 只用具名参数**：`just` 没有「recipe 后接具名参数」，
   recipe 之后的 token 会被当成**另一个 recipe 名**（早期还会被位置参数静默错绑成
   错误的值）。规则：recipe 不声明位置参数（变参透传 `*args` 除外）；可调项用顶层
   变量覆盖写在 recipe 名**之前**（`just variant=distroless builder`），同名环境变量兜底。
   见 [PRT-003-subproject-contract.md](../design/base/protocol/PRT-003-subproject-contract.md) §一·五；
   `just check` 已用 `script/check-just-params.sh` 拦截。
12. **文档必须带编号**：内容文档命名 `<类型>-<三位序号>-<名称>.md`
   （`DES-001-architecture.md`），新增取该类型最大序号 +1，跨类移动换类型码。
   `README.md` / `SKILL.md` / `docs/reference/` 不编号。文档里出现的 `just <recipe>`
   必须真实存在，不存在就删掉，不要留作示例。规则见
   [AI-002-doc-standard.md](AI-002-doc-standard.md) §七、§八，`just doc-check` 强制校验。
13. **未经允许不跑测试**：跑测试会消耗时间、可能触发下载与容器操作。执行
    `just test` / `go test` / `just ci-full`（含测试与物料校验）之前必须先得到
    用户的明确许可；用户说"跑一下测试"或给出具体命令时才跑。
    静态检查（`go build`、`golangci-lint`、`just check`、`just doc-check`）
    不属于测试，可直接执行。
14. **方向 ≠ 设计**：用户的一句话方向（"改成方法""拆掉这个包""提取出来"）只圈定形式，
    不圈定落点。存在两个以上合理落点（接收者是谁、归哪个包、顶层还是嵌套）时，
    先给 2 个候选 + 影响面（改哪些文件、要不要动公开 API），等选择后再动手。
    反例见 [AI-005-mistakes.md](AI-005-mistakes.md) A7。

## 上游取证

引用上游（官方 Paketo buildpack、CNB 文档、lifecycle 源码）时：

1. **先下载存档**到 `docs/reference/upstream/`，不要只靠联网阅读；
2. 结论写进 `docs/design/`，并在同处或 `docs/reference/upstream/README.md`
   标注证据文件与行号；
3. 上游更新时重新下载覆盖，并更新取证日期。

目录与已有快照见 [README.md](../reference/upstream/README.md)。
