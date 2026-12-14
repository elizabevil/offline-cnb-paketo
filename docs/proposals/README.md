# 提案（未来）

这里放**尚未实现**的设计、待拍板的决策、演进路线。

- 已完成的提案移入 [`docs/archive/`](../archive)
- 当前实现以 [`docs/design/`](../design) 为准
- pipeline 协议 v2 已定稿，见 [PRT-004-pipeline-protocol.md](../design/base/protocol/PRT-004-pipeline-protocol.md)

| 文档 | 状态 |
|---|---|
| [PRP-004-builder-package-split.md](PRP-004-builder-package-split.md) | 方案讨论，未实施 |
| [PRP-006-module-build-dedup.md](PRP-006-module-build-dedup.md) | 提案，暂不改代码 |
| [PRP-010-python-runtime-source.md](PRP-010-python-runtime-source.md) | 提案：Python 运行时来源（镜像/本地/物料） |
| [PRP-012-run-image-and-pind.md](PRP-012-run-image-and-pind.md) | 方案分析：真实 run image 与 RUNTIME_WORKSPACE |
| [PRP-013-runtime-lighter-base.md](PRP-013-runtime-lighter-base.md) | 提案：sidecar base 轻量化（distroless） |
| [PRP-014-runtime-provider-abstraction.md](PRP-014-runtime-provider-abstraction.md) | 提案：uv/fnm 工具可替换 |
| [PRP-015-pipeline-protocol-shape.md](PRP-015-pipeline-protocol-shape.md) | 提案：pipeline 协议形态（域 · 产物 · 步骤）——镜像与步骤合并 |
| [PRP-016-build-vars-registry.md](PRP-016-build-vars-registry.md) | 提案：构建期变量登记表合并（build-vars + variables → 一份，schema 2） |
| [PRP-011-python-wheel-cache.md](PRP-011-python-wheel-cache.md) | 基础路径已实施；§16 外部对照、§17 目标形态待评审 |
| [PRP-005-cache-target-contract.md](PRP-005-cache-target-contract.md) | 提案：cache target 契约与职责边界 |
| [PRP-007-pip-dest-path-alignment.md](PRP-007-pip-dest-path-alignment.md) | 只记录、暂不实施：`BP_PIP_DEST_PATH` 与 `BKS_WHEELS_DIR` 的关系 |
| [PRP-008-pip-install-layer-fingerprint.md](PRP-008-pip-install-layer-fingerprint.md) | 前置方案：依赖清单指纹，让 pip-install 层恢复 `cache=true` |
| [PRP-001-bksmartpacker-executor-tests.md](PRP-001-bksmartpacker-executor-tests.md) | 提案：bksmartpacker executor 级测试 |
| [PRP-003-bksmartpacker-platform-params.md](PRP-003-bksmartpacker-platform-params.md) | 提案：bksmartpacker 平台参数拆分（不保留旧 `BKS_PLATFORM`） |
| [PRP-002-bksmartpacker-log-highlight.md](PRP-002-bksmartpacker-log-highlight.md) | 提案：bksmartpacker 日志关键字高亮 |
