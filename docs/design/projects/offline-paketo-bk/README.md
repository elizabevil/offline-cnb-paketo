# offline-paketo-bk 设计索引

> 本目录放 `project/offline-paketo-bk` 的**需求、架构与决策**。
> 使用说明在 `project/offline-paketo-bk/docs/`。

## 文档与职责

| 文档 | 职责 |
|---|---|
| [REQ-001-requirements.md](REQ-001-requirements.md) | 需求与非目标 |
| [DES-020-architecture.md](DES-020-architecture.md) | 当前实现架构 |
| [DES-021-build-chain.md](DES-021-build-chain.md) | 构建链路：谁负责什么、产物落盘 |
| [DES-022-delta-from-paketo.md](DES-022-delta-from-paketo.md) | 与 offline-paketo 的差异 |
| [DES-023-smart-app-v2-analysis.md](DES-023-smart-app-v2-analysis.md) | 官方 smart-app-builder v2 分析 |
| [DES-024-v2-adoption-decisions.md](DES-024-v2-adoption-decisions.md) | v2 吸收 / 抛弃决策 |
| [ARC-022-v2-migration-scope.md](../../../archive/ARC-022-v2-migration-scope.md) | v2 改造范围与实现结果 |
| [PRP-009-python-matrix-analysis.md](../../../proposals/PRP-009-python-matrix-analysis.md) | Python 矩阵的现状、漂移与调整建议 |

## 阅读顺序

```text
requirements → architecture → build-chain → delta-from-paketo
                                             └→ smart-app-v2-analysis
                                                  └→ v2-adoption-decisions
                                                       └→ v2-migration-scope
```
