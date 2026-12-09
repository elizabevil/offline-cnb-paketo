# 文档目录

按**读者**与**用途**分四类，避免一篇文档同时承担多种职责。

| 目录 | 读者 | 内容 |
|---|---|---|
| [`design/`](design) | 开发 | 架构、流程、取舍、为什么这样做 |
| [`guides/`](guides) | 使用者 / 运维 | 怎么跑、怎么验证、故障怎么查 |
| [`ai/`](ai) | AI 代理 / 协作者 | 代码约束、提交与合并规则、入口与自查 |
| [`proposals/`](proposals) | 设计者 | **未来**：待拍板决策、演进路线、未实现方案 |
| [`archive/`](archive) | 考古 | **历史**：已完成/废弃方案，只读 |
| [`reference/`](reference) | 所有人 | **上游取证快照**：官方文档与源码的离线副本 |

> 分类规则：
> - `guides/` 只放操作步骤，不写设计/取舍/状态。
> - `reference/` 只放上游材料的离线副本与取证索引，结论写在 design 里。
> - `design/` 只写**当前实现**；未实现方案进 `proposals/`，已完成/废弃进 `archive/`。
> - 每篇文档顶部用 `> 状态：…` 标明：当前实现 / 提案 / 历史。

## 索引

### 项目文档（使用）

| 文档 | 说明 |
|---|---|
| [offline-paketo-bk 使用](../project/offline-paketo-bk/docs/README.md) | 命令、环境变量、测试入口 |
| [bk-build-delivery.md](guides/bk-build-delivery.md) | **BK 构建方案离线交付包** |

> offline-paketo 与 offline-paketo-bk 的需求/架构/决策统一在
> [design/projects/](design/projects/)；项目 `docs/` 只放使用说明。

### design（技术）

| 文档 | 说明 |
|---|---|
| [design/README.md](design/README.md) | **design 目录索引与职责划分** |
| [runtime-concepts.md](design/runtime/concepts.md) | **运行时单一入口：概念、角色、拓扑、导出模式、singleton** |
| [rootless-recommendation.md](design/runtime/rootless-recommendation.md) | **非 root 方案选择与命令** |
| [container-runtime.md](design/base/container-runtime.md) | **cnb 容器运行时抽象：podman/docker、多架构、无 SDK** |
| [cnb-binaries.md](design/base/cnb-binaries.md) | **cnb 单二进制决策与镜像注入边界** |
| [builder-filesystem.md](design/base/builder-filesystem.md) | **builder 镜像内目录结构（唯一清单）**：内置路径、构建期挂载、归属边界 |
| [architecture.md](design/base/architecture.md) | **当前架构与两条案例流程**（含 mermaid 图） |
| [boundaries.md](design/base/boundaries.md) | **功能边界与任务归属** |
| [check-command.md](design/base/check-command.md) | **cnb check 统一校验命令方案** |
| [constraints.md](design/base/constraints.md) | 基座约定：路径、平台命名、信任边界 |
| [pipeline.md](design/base/pipeline.md) | 一条流水线的完整链路（配置 → 计划 → 执行） |
| [buildpack-components.md](design/components/buildpack-components.md) | buildpack 组件契约与规则 |
| [protocol-layers.md](design/base/protocol-layers.md) | 协议分层、包 API、删除清单、**命名约束** |
| [build-chain.md](design/projects/offline-paketo-bk/build-chain.md) | 从源码到 s-mart 的完整数据流 |
| [protocol/protocol-spec.md](design/base/protocol/protocol-spec.md) | spec/* 的 API 形状、未知字段、测试与检查清单 |
| [protocol/lifecycle-contract.md](design/base/protocol/lifecycle-contract.md) | lifecycle 契约与导出语义 |
| [protocol/subproject-contract.md](design/base/protocol/subproject-contract.md) | 子项目 justfile 与目录契约 |
| [materials/adding-materials.md](design/base/materials/adding-materials.md) | 物料声明、lock 与新增流程 |
| [materials/materials-fetch.md](design/base/materials/materials-fetch.md) | 物料同步、校验与离线策略 |
| [components/bksmartpacker/fork.md](design/components/bksmartpacker/fork.md) | bksmartpacker fork 的维护与升级 |
| [components/bksmartpacker/vs-upstream.md](design/components/bksmartpacker/vs-upstream.md) | bksmartpacker 与上游功能对比 |

### proposals（未来）

| 文档 | 说明 |
|---|---|
| [python-runtime-source.md](proposals/python-runtime-source.md) | Python 运行时来源与内置默认（待办） |
| [runtime-provider-abstraction.md](proposals/runtime-provider-abstraction.md) | uv/fnm 可替换：运行时提供者抽象 |
| [module-build-dedup.md](proposals/module-build-dedup.md) | 模块重复构建与产物去重（待办） |
| [pip-dest-path-alignment.md](proposals/pip-dest-path-alignment.md) | pip 依赖目录：`BP_PIP_DEST_PATH` 与 `BKS_WHEELS_DIR`（待讨论） |
| [pip-install-layer-fingerprint.md](proposals/pip-install-layer-fingerprint.md) | pip-install 层缓存：依赖清单指纹（前置方案） |

| [run-image-and-pind.md](proposals/run-image-and-pind.md) | 真实 run image、pind/dind 与 RUNTIME_WORKSPACE |

### archive（历史）

| 文档 | 说明 |
|---|---|
| [buildpack-split-progress.md](archive/buildpack-split-progress.md) | buildpack 拆分进度（已完成） |
| [test-layout-migration.md](archive/test-layout-migration.md) | 测试目录分层：通用 CNB 与 BK 私有协议（已实施） |
| [2026-12-07-build-time-uv-unification.md](archive/2026-12-07-build-time-uv-unification.md) | 构建期 uv 统一重构的 review 与处理结果 |
| [env-vars-naming.md](archive/env-vars-naming.md) | 环境变量命名收敛（已实施） |
| [docs-sync-after-cf13c246.md](archive/docs-sync-after-cf13c246.md) | cf13c246 之后文档同步（已实施） |
| [executor-helper-boundaries.md](archive/executor-helper-boundaries.md) | executor 辅助函数边界（已实施） |
| [bk-build-logic.md](archive/bk-build-logic.md) | pack 时代的 BK 构建逻辑 |
| [bk-export-layout.md](archive/bk-export-layout.md) | layout 导出实验 |
| [paketo-vs-heroku.md](archive/paketo-vs-heroku.md) | Paketo 与 Heroku 对比 |
| [base-roadmap.md](archive/base-roadmap.md) | 基座待拍板决策与演进路线 |
| [bk-export-plan.md](archive/bk-export-plan.md) | BK 导出改造的提交计划 |
| [offline-paketo-history.md](archive/offline-paketo-history.md) | offline-paketo 旧实现 |
| [offline-paketo-bk-history.md](archive/offline-paketo-bk-history.md) | offline-paketo-bk 旧实现 |

### guides（对外）

| 文档 | 说明 |
|---|---|
| [binaries/](guides/binaries/) | **二进制工具使用**：cnb / bksmartpacker 命令参考 |
| [verify.md](guides/verify.md) | L1–L6 验证手册（含 libc 一致性检查） |
| [arm64.md](guides/arm64.md) | arm64 验证：架构边界、物料固定、断言步骤 |
| [troubleshooting/](guides/troubleshooting/) | 故障排查与踩坑（deployment/pitfalls/private-python-deps） |

### ai（AI 开发）

| 文档 | 说明 |
|---|---|
| [agents.md](ai/agents.md) | AI 入口：必读清单、命令、约束、自查 |
| [package-layout.md](ai/package-layout.md) | 包与目录约定 |
| [go-build.md](ai/go-build.md) | Go 构建、检查与自动化映射 |
| [git-workflow.md](ai/git-workflow.md) | 提交规范：一提交一事、禁止修补堆积、历史合并后验证 |

## 约定

1. **一个文档只属于一类**：需求不写实现，设计不写操作步骤，指南不写取舍。
2. **新增文档先选目录**，不要放到 `docs/` 根下。
3. 跨类引用用相对链接，不要复制内容。
