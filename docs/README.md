# 文档目录

按**读者**与**用途**分六类，避免一篇文档同时承担多种职责。

| 目录 | 读者 | 内容 |
|---|---|---|
| [`design/`](design) | 开发 | 架构、流程、取舍、为什么这样做 |
| [`guides/`](guides) | 使用者 / 运维 | 怎么跑、怎么验证、故障怎么查 |
| [`ai/`](ai) | AI 代理 / 协作者 | 代码约束、提交与合并规则、入口与自查 |
| [`proposals/`](proposals) | 设计者 | **未来**：待拍板决策、演进路线、未实现方案 |
| [`project/`](project) | 协作者 | **项目约束**：环境、操作流程、已知缺陷（可随时修改） |
| [`archive/`](archive) | 考古 | **历史**：已完成/废弃方案，只读 |
| [`reference/`](reference) | 所有人 | **上游取证快照**：官方文档与源码的离线副本 |

> 分类规则：
> - `guides/` 只放操作步骤，不写设计/取舍/状态。
> - `reference/` 只放上游材料的离线副本与取证索引，结论写在 design 里。
> - `design/` 只写**当前实现**；未实现方案进 `proposals/`，已完成/废弃进 `archive/`。
> - 每篇文档顶部用 `> 状态：…` 标明：当前实现 / 提案 / 历史。
> - **明细只在所属目录的 `README.md` 维护**，本页不复制，避免两处漂移。
> - **命名带编号**：`<类型>-<三位序号>-<名称>.md`（`DES-001-architecture.md`），
>   规则见 [AI-002-doc-standard.md](ai/AI-002-doc-standard.md) §七，`just doc-check` 强制校验。

## 子目录索引

| 目录 | 索引 |
|---|---|
| design | [`design/README.md`](design/README.md)（基座 / 配置 / 运行时 / 组件 / 项目） |
| proposals | [`proposals/README.md`](proposals/README.md) |
| archive | [`archive/README.md`](archive/README.md) |
| guides | 见下方「guides」小节（无独立 README） |
| reference | [`reference/upstream/README.md`](reference/upstream/README.md)（取证来源与日期） |
| ai | 见下方「ai」小节 |

## 必读入口

| 文档 | 说明 |
|---|---|
| [DES-001-architecture.md](design/base/DES-001-architecture.md) | 当前架构与两条案例流程 |
| [DES-007-constraints.md](design/base/DES-007-constraints.md) | 基座约定：路径、平台命名、信任边界 |
| [DES-027-concepts.md](design/runtime/DES-027-concepts.md) | 运行时单一入口：概念、角色、拓扑、导出模式 |
| [PRT-003-subproject-contract.md](design/base/protocol/PRT-003-subproject-contract.md) | 子项目 justfile 契约（含参数约定） |
| [PRT-004-pipeline-protocol.md](design/base/protocol/PRT-004-pipeline-protocol.md) | **pipeline 协议 v2（cnb/v2）**：矩阵、依赖图、类型化 stage、镜像契约 |
| [AI-001-agents.md](ai/AI-001-agents.md) | AI 入口：必读清单、命令、约束、自查 |
| [GUD-011-verify.md](guides/GUD-011-verify.md) | L1–L6 验证手册 |

## 项目文档（使用）

| 文档 | 说明 |
|---|---|
| [offline-paketo-bk 使用](../project/offline-paketo-bk/docs/README.md) | 命令、环境变量、测试入口 |
| [GUD-004-bk-build-delivery.md](guides/GUD-004-bk-build-delivery.md) | **BK 构建方案离线交付包** |

> offline-paketo 与 offline-paketo-bk 的需求/架构/决策统一在
> [design/projects/](design/projects/)；项目 `docs/` 只放使用说明。

## guides（对外）

| 文档 | 说明 |
|---|---|
| [binaries/](guides/binaries/) | **二进制工具使用**：cnb / bksmartpacker 命令参考 |
| [GUD-012-just-invocation.md](guides/GUD-012-just-invocation.md) | **just 调用速查**：入口、具名参数与环境变量、参数对照表 |
| [GUD-013-runtime-setup.md](guides/GUD-013-runtime-setup.md) | Debian 13 容器运行时准备：podman / docker / qemu-user 安装与启动 |
| [GUD-011-verify.md](guides/GUD-011-verify.md) | L1–L6 验证手册（含 libc 一致性检查） |
| [GUD-001-arm64.md](guides/GUD-001-arm64.md) | arm64 验证：架构边界、物料固定、断言步骤 |
| [GUD-004-bk-build-delivery.md](guides/GUD-004-bk-build-delivery.md) | BK 交付包生成与校验 |
| [runtime-tests/](guides/runtime-tests/) | runtime 测试矩阵与非 root/rootful 结果 |
| [troubleshooting/](guides/troubleshooting/) | 故障排查与踩坑（deployment / pitfalls / private-python-deps） |

## ai（AI 开发）

| 文档 | 说明 |
|---|---|
| [AI-001-agents.md](ai/AI-001-agents.md) | AI 入口：必读清单、命令、约束、自查 |
| [AI-002-doc-standard.md](ai/AI-002-doc-standard.md) | **文档标准（根本约束）**：目录身份、编号、状态 |
| [AI-008-test-standard.md](ai/AI-008-test-standard.md) | **测试规范**：给用户命令的规则、目录边界、验收分层 |
| [AI-005-mistakes.md](ai/AI-005-mistakes.md) | **协作事故记录**：真实犯过的错与判据 |
| [AI-003-git-workflow.md](ai/AI-003-git-workflow.md) | 提交规范：一提交一事、禁止修补堆积 |
| [AI-004-go-build.md](ai/AI-004-go-build.md) | Go 构建、检查与自动化映射 |
| [AI-007-shell-build.md](ai/AI-007-shell-build.md) | 构建期 Shell 脚本规范 |
| [AI-006-package-layout.md](ai/AI-006-package-layout.md) | 包与目录约定 |
| [skills/](ai/skills/) | 可复用的 AI 技能（如 doc-change） |

## 约定

1. **一个文档只属于一类**：需求不写实现，设计不写操作步骤，指南不写取舍。
2. **新增文档先选目录**，不要放到 `docs/` 根下；明细登记到所属目录的 `README.md`。
3. 跨类引用用相对链接，不要复制内容。
