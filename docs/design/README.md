# design/ 索引

`docs/design/` 只放**当前实现**的技术设计：架构、职责边界、协议、物料规则、项目决策。
历史方案在 `docs/archive/`，踩坑在 `docs/guides/`，待决策在 `docs/proposals/`。

## 一、基座（跨项目）

| 文档 | 职责 |
|---|---|
| [DES-001-architecture.md](base/DES-001-architecture.md) | 整体分层与两条案例 |
| [DES-006-cnb-binaries.md](base/DES-006-cnb-binaries.md) | **cnb 单二进制决策与镜像注入边界** |
| [DES-002-boundaries.md](base/DES-002-boundaries.md) | **功能边界与任务归属** |
| [DES-005-check-command.md](base/DES-005-check-command.md) | **cnb check 统一校验命令方案** |
| [DES-014-verification-levels.md](base/DES-014-verification-levels.md) | **验收分层（L1–L6）** |
| [DES-009-env-vars.md](base/DES-009-env-vars.md) | **参数与环境变量管理**：命名、网络、登记表 |
| [DES-012-pipeline.md](base/DES-012-pipeline.md) | 流水线如何被执行 |
| [DES-007-constraints.md](base/DES-007-constraints.md) | 基座约定：路径、布局、校验规则 |
| [DES-013-protocol-layers.md](base/DES-013-protocol-layers.md) | 协议分层总览 |
| [base/protocol/](base/protocol/) | spec / lifecycle / 子项目契约 / **pipeline 协议 v2** |
| [base/materials/](base/materials/) | 物料声明、锁、同步 |
| [DES-004-cache-layout.md](base/DES-004-cache-layout.md) | **构建缓存布局**：target、shared、复用与清理边界 |
| [DES-003-builder-filesystem.md](base/DES-003-builder-filesystem.md) | **builder 镜像内目录结构（唯一清单）** |
| [DES-008-container-runtime.md](base/DES-008-container-runtime.md) | **容器运行时抽象**：podman/docker、多架构、无 SDK |

## 二、配置

- [README.md](config/README.md) — 各配置文件（toml）的含义、作用与功能范围

## 三、运行时

| 文档 | 职责 |
|---|---|
| [README.md](runtime/README.md) | 运行时文档索引 |
| [DES-027-concepts.md](runtime/DES-027-concepts.md) | 概念、角色、拓扑、导出模式、singleton |
| [DES-028-rootless-recommendation.md](runtime/DES-028-rootless-recommendation.md) | 非 root 方案选择与命令 |
| [DES-026-cache.md](runtime/DES-026-cache.md) | runtime image 缓存需求与决策 |

测试矩阵属于**测试参考**，见 [guides/runtime-tests/](../guides/runtime-tests/)。

## 四、组件

| 文档 | 职责 |
|---|---|
| [DES-018-buildpack-components.md](components/DES-018-buildpack-components.md) | 自研 buildpack 组件契约 |
| [README.md](components/bksmartpacker/README.md) | bksmartpacker fork / 对比 |

## 五、项目

| 文档 | 职责 |
|---|---|
| [README.md](projects/offline-paketo/README.md) | 纯 CNB 离线构建设计 |
| [README.md](projects/offline-paketo-bk/README.md) | BK 侧需求、架构与 v2 决策 |
| [DES-019-alignment-checklist.md](projects/DES-019-alignment-checklist.md) | 两个项目的门禁顺序与对齐差距 |

## 规则

- 一个文档只承担一种职责；交叉引用用链接，不复制内容。
- 跨项目内容放 `base/`，运行时放 `runtime/`，项目专属放 `projects/<name>/`。
- 测试结果/矩阵放 `docs/guides/`，不进 design。
