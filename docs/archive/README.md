# 归档（历史）

这里放**已完成或已废弃**的设计记录：当时的取舍、踩过的坑、迁移过程。

- 只读，不再更新；命令与路径可能已失效
- 需要当前做法时，看 [`docs/design/`](../design) 或 [`docs/proposals/`](../proposals)

| 文档 | 内容 |
|---|---|
| [buildpack-split-progress.md](buildpack-split-progress.md) | buildpack 拆分进度与当时的迁移步骤（已完成） |
| [bk-build-logic.md](bk-build-logic.md) | `pack builder create` 时代的 BK 构建逻辑 |
| [bk-export-layout.md](bk-export-layout.md) | layout 导出实验记录（当前走 daemon） |
| [paketo-vs-heroku.md](paketo-vs-heroku.md) | Paketo 与 Heroku 上游对比（Heroku 已移除） |
| [offline-paketo-history.md](offline-paketo-history.md) | offline-paketo 的旧实现与结构变更 |
| [offline-paketo-bk-history.md](offline-paketo-bk-history.md) | offline-paketo-bk 的旧实现与导出方式演进 |
| [offline-paketo-bk-v2-backlog.md](offline-paketo-bk-v2-backlog.md) | v2 待办与决策记录 |
| [base-roadmap.md](base-roadmap.md) | 基座演进路线（部分已被后续实现取代） |
| [bk-export-plan.md](bk-export-plan.md) | BK 导出改造的提交计划 |
| [platform-env-injection.md](platform-env-injection.md) | 构建变量注入：platform env 目录方案（已实现） |
| [script-test-migration.md](script-test-migration.md) | 脚本与测试目录迁移（P0–P3 已实施） |
| [2026-12-07-build-time-uv-unification.md](2026-12-07-build-time-uv-unification.md) | 构建期 uv 统一重构的 review 与逐条处理结果 |
| [cli-struct-refactor.md](cli-struct-refactor.md) | bksmartpacker CLI 结构体化（已实施） |
| [runtime-matrix-doc-structure.md](runtime-matrix-doc-structure.md) | Runtime 测试矩阵文档结构（已实施） |
| [package-size-optimization.md](package-size-optimization.md) | 镜像包体积优化（D1 已验证，D6 被否决） |
| [check-command-migration.md](check-command-migration.md) | cnb check 命令迁移记录 |
| [final-configuration.md](final-configuration.md) | 配置/版本/镜像命名最终方案（已随实现落地） |
| [env-vars-naming.md](env-vars-naming.md) | 环境变量命名收敛（已实施） |
| [docs-sync-after-cf13c246.md](docs-sync-after-cf13c246.md) | cf13c246 之后的文档同步（已实施） |
| [executor-helper-boundaries.md](executor-helper-boundaries.md) | executor 辅助函数边界（已实施） |
| [test-layout-migration.md](test-layout-migration.md) | 测试目录分层：通用 CNB 与 BK 私有协议（已实施） |

## 历史脚本

| 路径 | 说明 |
|---|---|
| [scripts/d1_union_package.py](scripts/d1_union_package.py) | D1 union 补层脚本（已被 v2 取代） |
| [scripts/dedup_smart.py](scripts/dedup_smart.py) | D1 多 tag + 硬链接去重（已被 v2 取代） |
| [scripts/d6_test_package.py](scripts/d6_test_package.py) | D6 多镜像 manifest 验证包（平台否决） |
| [scripts/d6_thin_package.py](scripts/d6_thin_package.py) | D6 薄层测试包（平台否决） |
